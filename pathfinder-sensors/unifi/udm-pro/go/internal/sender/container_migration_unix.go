//go:build linux || freebsd || darwin

package sender

import(
 "context"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"
 "sort"
 "strings"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
)

// MigrationProgress counts only legacy names retired after the matching
// new custody boundary is durable. A repeated invocation can resume after
// interruption without rebuilding already published containers.
type MigrationProgress struct{
 PendingMembers int
 LegacyReceipts int
 Containers int
 EncodedBytes int64
 Records int64
}

// MigrateContainerPool is an explicit offline transaction with the same
// exclusive lock used by both sender runtimes. Producers may keep writing
// independent releases. No network access, decoding or recompression.
func MigrateContainerPool(ctx context.Context,root string,limit,wireLimit int64,budget *VolumeBudget,sensor string,report func(MigrationProgress))(progress MigrationProgress,err error){
 if ctx==nil{return progress,ErrConflict}
 p,err:=openContainerPool(root,limit,wireLimit,budget,sensor,true);if err!=nil{return progress,err}
 defer func(){err=errors.Join(err,p.Close())}()
 old:=&Pool{root:root}
 entries,err:=os.ReadDir(root);if err!=nil{return progress,err}
 pending:=map[string]pendingHeader{}
 receipts:=map[string]settlement{}
 // Validate the entire remaining legacy namespace before retiring any
 // legacy name. The old ACK format binds exact descriptor and receipt.
 for _,e:=range entries{
  if ctx.Err()!=nil{return progress,ctx.Err()}
  name:=e.Name();key:=strings.TrimSuffix(name,filepath.Ext(name))
  switch filepath.Ext(name){
  case ".batch":
   h,e:=old.readHeader(key);if e!=nil{return progress,e}
   if !p.managed(h.d){return progress,ErrConflict}
   pending[key]=h
  case ".ack":
   a,e:=old.receipt(key);if e!=nil{return progress,e}
   if !p.managed(a.Descriptor){return progress,ErrConflict}
   receipts[key]=a
  }
 }
 for key,a:=range receipts{
  if h,ok:=pending[key];ok&&h.d!=a.Descriptor{return progress,ErrConflict}
  if _,ok:=p.members[key];ok{return progress,ErrConflict}
  if d,ok:=p.acknowledged[key];ok&&d!=a.Descriptor{return progress,ErrConflict}
 }
 for key,h:=range pending{
  if m,ok:=p.members[key];ok&&m.d!=h.d{return progress,ErrConflict}
  if d,ok:=p.acknowledged[key];ok&&d!=h.d{return progress,ErrConflict}
 }
 emit:=func(){if report!=nil{report(progress)}}
 // First reconcile any already migrated ACKs. Retire the old body only
 // under exact receiver proof, then the old receipt. Both are optional
 // after an interrupted cleanup; the new aggregate proof remains.
 retireACK:=func(key string)error{
  if h,ok:=pending[key];ok{
   if p.acknowledged[key]!=h.d{return ErrConflict}
   if e:=os.Remove(old.path(key,".batch"));e!=nil{return e}
   delete(pending,key)
  }
  if e:=os.Remove(old.path(key,".ack"));e!=nil{return e}
  delete(receipts,key);progress.LegacyReceipts++
  return nil
 }
 for key,a:=range receipts{
  if d,ok:=p.acknowledged[key];ok{
   if d!=a.Descriptor{return progress,ErrConflict}
   if err=retireACK(key);err!=nil{return progress,err}
  }
 }
 if err=p.syncDir();err!=nil{return progress,err}
 // Group previous individual authenticated ACKs into bounded receipt
 // rosters. Preserve their exact fields; mark the provenance explicitly.
 for len(receipts)>0{
  if ctx.Err()!=nil{return progress,ctx.Err()}
  headers:=make([]pendingHeader,0,len(receipts))
  for key,a:=range receipts{headers=append(headers,pendingHeader{key:key,d:a.Descriptor})}
  sortMigrationHeaders(headers)
  plan,e:=selectBulkPlan(headers,wireLimit);if e!=nil{return progress,e}
  response:=bulk.Response{Status:"preserved",ManifestSHA256:plan.ID}
  for _,d:=range plan.Manifest.Members{response.Receipts=append(response.Receipts,bulk.Receipt(receipts[batchKey(Descriptor(d))].Receipt))}
  if e=bulk.ValidateResponse(plan,response);e!=nil{return progress,e}
  a:=containerACK{Manifest:plan.Manifest,Response:response,LegacyReceipts:true}
  raw,e:=json.Marshal(a);if e!=nil{return progress,e}
  if len(raw)>containerACKLimit{return progress,ErrReceipt}
  if int64(len(raw))>p.limit-p.used{return progress,ErrPoolCapacity}
  if e=p.budget.write(root,uint64(len(raw)),true,func()error{return old.publish(p.ackPath(plan.ID),raw)});e!=nil{return progress,e}
  if e=p.rememberACK(plan.ID,a,int64(len(raw)));e!=nil{return progress,e}
  for _,d:=range plan.Manifest.Members{if e=retireACK(batchKey(Descriptor(d)));e!=nil{return progress,e}}
  if e=p.syncDir();e!=nil{return progress,e}
  emit()
 }
 // If interrupted after new container publication, verify that container
 // once sequentially before retiring any remaining duplicate legacy names.
 for _,c:=range p.pending{
  if ctx.Err()!=nil{return progress,ctx.Err()}
  overlap:=false
  for _,d:=range c.Plan.Manifest.Members{if _,ok:=pending[batchKey(Descriptor(d))];ok{overlap=true;break}}
  if !overlap{continue}
  f,e:=c.Open();if e!=nil{return progress,e}
  plan,e:=bulk.ReadManifest(f,wireLimit)
  if e==nil{e=bulk.ReadMembers(f,plan,func(_ bulk.Descriptor,_ []byte)error{return ctx.Err()})}
  if e=errors.Join(e,f.Close());e!=nil{return progress,e}
  if e=p.syncDir();e!=nil{return progress,e}
  for _,v:=range c.Plan.Manifest.Members{
   key:=batchKey(Descriptor(v))
   if h,ok:=pending[key];ok{
    if h.d!=Descriptor(v){return progress,ErrConflict}
    if e=os.Remove(old.path(key,".batch"));e!=nil{return progress,e}
    delete(pending,key)
    progress.PendingMembers++;progress.EncodedBytes+=int64(v.EncodedBytes);progress.Records+=int64(v.RecordCount)
   }
  }
  if e=p.syncDir();e!=nil{return progress,e}
  emit()
 }
 // A durable ACK with exact membership also permits retiring any
 // residual legacy body even if its original .ack name is already gone.
 for key,h:=range pending{
  if d,ok:=p.acknowledged[key];ok{
   if d!=h.d{return progress,ErrConflict}
   if err=os.Remove(old.path(key,".batch"));err!=nil{return progress,err}
   delete(pending,key)
  }
 }
 if err=p.syncDir();err!=nil{return progress,err}
 // Build one stable bounded roster at a time. bulk.Write proves original
 // encoded hashes while copying. No old file is removed on write failure.
 for len(pending)>0{
  if ctx.Err()!=nil{return progress,ctx.Err()}
  headers:=make([]pendingHeader,0,len(pending))
  for _,h:=range pending{headers=append(headers,h)}
  sortMigrationHeaders(headers)
  plan,e:=selectBulkPlan(headers,wireLimit);if e!=nil{return progress,e}
  c,e:=p.Publish(plan.Manifest,func(d bulk.Descriptor)(io.ReadCloser,error){
   if ctx.Err()!=nil{return nil,ctx.Err()}
   return old.openBulkMember(d)
  })
  if e!=nil{return progress,e}
  if c.Plan.ID!=plan.ID{return progress,ErrConflict}
  for _,d:=range plan.Manifest.Members{
   key:=batchKey(Descriptor(d))
   if e=os.Remove(old.path(key,".batch"));e!=nil{return progress,e}
   delete(pending,key);progress.PendingMembers++;progress.EncodedBytes+=int64(d.EncodedBytes);progress.Records+=int64(d.RecordCount)
  }
  if e=p.syncDir();e!=nil{return progress,e}
  progress.Containers++;emit()
 }
 // Strict runtime open must now see only container-format artifacts.
 entries,err=os.ReadDir(root);if err!=nil{return progress,err}
 for _,e:=range entries{
  if strings.HasSuffix(e.Name(),".batch")||strings.HasSuffix(e.Name(),".ack"){return progress,ErrConflict}
 }
 return progress,nil
}

func sortMigrationHeaders(h []pendingHeader){
 sort.Slice(h,func(i,j int)bool{
  if h[i].staged.Equal(h[j].staged){return h[i].key<h[j].key}
  return h[i].staged.Before(h[j].staged)
 })
}
