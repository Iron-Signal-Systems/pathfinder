package capture

import (
 "errors"
 "sync"
 "sync/atomic"
)

// UploadRegistry owns a bounded set of live registrations. The capture
// path reads an immutable snapshot; publication precedes acknowledgement.
type UploadRegistry struct{
 mu sync.Mutex
 active map[UploadTuple]*UploadLease
 snapshot atomic.Pointer[UploadMatcher]
}
type UploadLease struct{
 registry *UploadRegistry
 tuple UploadTuple
 once sync.Once
}
func(r *UploadRegistry)Register(t UploadTuple)(*UploadLease,error){
 t,err:=t.validate();if err!=nil{return nil,err}
 r.mu.Lock();defer r.mu.Unlock()
 if len(r.active)>=256{return nil,errors.New("upload registration capacity reached")}
 if _,ok:=r.active[t];ok{return nil,errors.New("upload tuple already registered")}
 if r.active==nil{r.active=make(map[UploadTuple]*UploadLease)}
 l:=&UploadLease{registry:r,tuple:t}
 r.active[t]=l
 if err=r.publish();err!=nil{delete(r.active,t);return nil,err}
 return l,nil
}
func(r *UploadRegistry)publish()error{
 tuples:=make([]UploadTuple,0,len(r.active))
 for t:=range r.active{tuples=append(tuples,t)}
 m,err:=CompileUploadTuples(tuples);if err!=nil{return err}
 r.snapshot.Store(&m)
 return nil
}
func(r *UploadRegistry)Snapshot()UploadMatcher{
 if r==nil{return UploadMatcher{}}
 if m:=r.snapshot.Load();m!=nil{return *m}
 return UploadMatcher{}
}
func(l *UploadLease)Release()error{
 l.once.Do(func(){
  r:=l.registry;r.mu.Lock();defer r.mu.Unlock()
  if r.active[l.tuple]==l{delete(r.active,l.tuple)
   // All entries were validated at insertion. On an unexpected error
   // fail open for evidence preservation rather than retain stale rules.
   if err:=r.publish();err!=nil{r.snapshot.Store(nil)}
  }
 })
 return nil
}
