//go:build linux || freebsd || darwin

package sender

import(
 "errors"
 "fmt"
 "math"
 "os"
 "path/filepath"
 "strings"
)

// recoverBulk has one metadata-only namespace scan. Do not read or
// decompress pending payloads here. The exact immutable bytes are proven
// on bulk.Write and decoded/validated by the receiver before settlement.
// ACKs are the existing durable authenticated-receipt format. All names,
// descriptors, receipts, and identity bindings must be checked before
// cleanup begins, including conflicts across ACK/pending pairs.
func(p *Pool) recoverBulk(sensor string)error{
 entries,err:=os.ReadDir(p.root);if err!=nil{return err}
 headers:=make(map[string]pendingHeader)
 receipts:=make(map[string]settlement)
 var temporary []string
 sizes:=make(map[string]int64)
 var total int64
 managed:=func(d Descriptor)bool{return d.SensorID==sensor&&(d.Stream!="observations"||d.SchemaVersion==ManagedObservationVersion)}
 for _,e:=range entries{
  name:=e.Name()
  if name==".lock"{continue}
  info,err:=e.Info();if err!=nil{return err}
  if !info.Mode().IsRegular()||info.Size()<0{return errors.New("sender: invalid bulk recovery object")}
  if strings.HasPrefix(name,".pending-"){
   temporary=append(temporary,name)
   continue
  }
  suffix:=filepath.Ext(name);key:=strings.TrimSuffix(name,suffix)
  if !validDigest(key){return fmt.Errorf("sender: unknown pool artifact %q",name)}
  size:=info.Size()
  switch suffix{
  case ".batch":
   h,e:=p.readHeader(key);if e!=nil{return e}
   if !managed(h.d){return ErrConflict}
   headers[key]=h
   if size>math.MaxInt64-poolMetaLimit{return errors.New("sender: pool accounting overflow")}
   size+=poolMetaLimit
  case ".ack":
   a,e:=p.receipt(key);if e!=nil{return e}
   if !managed(a.Descriptor){return ErrConflict}
   receipts[key]=a
  default:return fmt.Errorf("sender: unknown pool artifact %q",name)
  }
  if size>math.MaxInt64-total{return errors.New("sender: pool accounting overflow")}
  total+=size;sizes[name]=size
 }
 var settled []string
 for key,a:=range receipts{
  if h,ok:=headers[key];ok{
   if h.d!=a.Descriptor{return ErrConflict}
   settled=append(settled,key)
  }
 }
 // Receipt names may have survived an interruption before the previous
 // directory sync. Establish their durability BEFORE unlinking anything.
 if len(settled)>0||len(temporary)>0{
  if err=p.syncDir();err!=nil{return err}
  for _,key:=range settled{
   if err=os.Remove(p.path(key,".batch"));err!=nil{return err}
   total-=sizes[key+".batch"];delete(headers,key)
  }
  for _,name:=range temporary{if err=os.Remove(p.path(name,""));err!=nil{return err}}
  if err=p.syncDir();err!=nil{return err}
 }
 // No duplicate header/receipt scans or payload validation at startup.
 // Keep the same indexes and reserve accounting as ordinary Pool open.
 p.headers=headers;p.headersValid=true
 p.receipts=make(map[string]map[string]Descriptor)
 for key,a:=range receipts{p.indexReceipt(key,a.Descriptor)}
 p.receiptsValid=true;p.accounted=total;p.accountingValid=true
 return nil
}
