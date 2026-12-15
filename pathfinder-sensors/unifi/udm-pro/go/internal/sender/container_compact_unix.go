//go:build linux || freebsd || darwin

package sender

import (
 "context"
 "errors"
 "os"
 "sort"
 "path/filepath"
 "syscall"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
)

// CompactContainerReceipts retires whole aggregate ACKs only when EVERY
// original member is no longer replayable from its producer. No age or
// capacity pressure grants deletion authority. max bounds the number
// of ACK containers examined per invocation; cancellation is checked
// between containers. Mixed-lane migrated containers are supported.
func(p *ContainerPool) CompactContainerReceipts(ctx context.Context,max int,lanes ...*ReleaseSpool)(int,error){
 if ctx==nil||max<1||len(lanes)==0||len(lanes)>6{return 0,ErrConflict}
 byLane:=map[string]*ReleaseSpool{}
 roots:=map[string]bool{}
 for _,s:=range lanes{
  if s==nil||s.sensor!=p.sensor||wirelessLocal(s.stream,s.version)&&!p.wirelessAdmission||roots[s.root]||overlaps(p.root,s.root){return 0,ErrConflict}
  k:=receiptLane(s.sensor,s.stream,s.version)
  if byLane[k]!=nil{return 0,ErrConflict}
  byLane[k]=s;roots[s.root]=true
 }
 p.mu.Lock()
 if err:=p.valid();err!=nil{p.mu.Unlock();return 0,err}
 ids:=make([]string,0,len(p.acks))
 for id:=range p.acks{ids=append(ids,id)}
 sort.Strings(ids)
 // Rotate through the snapshot to avoid starvation behind retained ACKs.
 start:=sort.SearchStrings(ids,p.compactAfter)
 for start<len(ids)&&ids[start]==p.compactAfter{start++}
 if start==len(ids){start=0}
 ids=append(append([]string(nil),ids[start:]...),ids[:start]...)
 p.mu.Unlock()
 removed:=0
 for _,id:=range ids{
  if max==0||ctx.Err()!=nil{break}
  max--
  p.mu.Lock()
  a,ok:=p.acks[id]
  p.compactAfter=id
  p.mu.Unlock()
  if !ok{continue}
  n,err:=p.compactContainerACK(id,a,byLane)
  removed+=n
  if err!=nil{return removed,err}
 }
 return removed,nil
}

func(p *ContainerPool) compactContainerACK(id string,candidate containerACK,byLane map[string]*ReleaseSpool)(int,error){
 selected:=map[string]*ReleaseSpool{}
 for _,d:=range candidate.Manifest.Members{
  key:=receiptLane(d.SensorID,d.Stream,d.SchemaVersion)
  s:=byLane[key]
  if s==nil{return 0,nil} // no authoritative replay fence
  selected[key]=s
 }
 keys:=make([]string,0,len(selected))
 for k:=range selected{keys=append(keys,k)}
 sort.Strings(keys)
 var locks []*os.File
 defer func(){for i:=len(locks)-1;i>=0;i--{_ = locks[i].Close()}}()
 origins:=map[string]originState{}
 // All handoff locks before release locks, deterministic order. Do not
 // block behind a live rollover; leave that ACK for a later pass.
 for _,k:=range keys{
  l,err:=selected[k].lock(".handoff-lock",true)
  if err!=nil{if isContainerLockBusy(err){return 0,nil};return 0,err}
  locks=append(locks,l)
 }
 for _,k:=range keys{
  s:=selected[k]
  l,err:=s.lock(".release-lock",true)
  if err!=nil{if isContainerLockBusy(err){return 0,nil};return 0,err}
  locks=append(locks,l)
  o,err:=s.readOrigin()
  if errors.Is(err,os.ErrNotExist){return 0,nil}
  if err!=nil{return 0,err}
  if err=o.verifyRoot(o.ActiveRoot);err!=nil{return 0,err}
  origins[k]=o
  // Make absence of the producer's retired release names durable.
  if err=(&Pool{root:s.root}).syncDir();err!=nil{return 0,err}
 }
 p.mu.Lock();defer p.mu.Unlock()
 if err:=p.valid();err!=nil{return 0,err}
 if _,ok:=p.acks[id];!ok{return 0,nil}
 a,plan,size,err:=p.parseACK(id)
 if err!=nil{return 0,err}
 if plan.ID!=id||bulk.ValidateResponse(plan,candidate.Response)!=nil{return 0,ErrReceipt}
 if _,ok:=p.pending[id];ok{return 0,nil}
 for _,v:=range a.Manifest.Members{
  d:=Descriptor(v);key:=batchKey(d)
  k:=receiptLane(d.SensorID,d.Stream,d.SchemaVersion)
  s,o:=selected[k],origins[k]
  if s==nil{return 0,ErrConflict}
  seq,ok:=o.sequence(d.BatchID)
  if !ok||seq>o.Closed{return 0,nil}
  if _,ok:=p.members[key];ok{return 0,nil}
  if prior,ok:=p.acknowledged[key];!ok||prior!=d{return 0,ErrConflict}
  if _,err=os.Lstat(s.path(key));err==nil{return 0,nil}else if !errors.Is(err,os.ErrNotExist){return 0,err}
 }
 if _,err=os.Lstat(filepath.Join(p.root,id+".bulk"));err==nil{return 0,nil}else if !errors.Is(err,os.ErrNotExist){return 0,err}
 if err=p.syncDir();err!=nil{return 0,err}
 if err=os.Remove(p.ackPath(id));err==nil{err=p.syncDir()}
 if err!=nil{p.fault=err;return 0,err}
 p.used-=size
 delete(p.acks,id)
 for _,v:=range a.Manifest.Members{delete(p.acknowledged,batchKey(Descriptor(v)))}
 return 1,nil
}

func isContainerLockBusy(err error)bool{return errors.Is(err,syscall.EWOULDBLOCK)||errors.Is(err,syscall.EAGAIN)}
