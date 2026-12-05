//go:build linux || freebsd || darwin

package sender

import(
 "container/heap"
 "errors"
 "time"
)

// Pool mutation notifications are advisory and bounded. Overflow or an
// uncertain durable mutation triggers a complete snapshot, not lost work.
// All notification fields are protected by the pool mutex.
const maxAdmissionChanges=4096
func(p *Pool) wakeAdmission(){
 if p.admissionWake!=nil{select{case p.admissionWake<-struct{}{}:default:}}
}
func(p *Pool) noteAdmission(key string,h pendingHeader){
 if !p.delivering{return}
 if !p.admissionReset{
  p.admissionChanges[key]=h
  if len(p.admissionChanges)>maxAdmissionChanges{
   p.admissionChanges=make(map[string]pendingHeader);p.admissionReset=true
  }
 }
 p.wakeAdmission()
}
func(p *Pool) takeAdmissionChanges()(map[string]pendingHeader,bool,error){
 p.mu.Lock();defer p.mu.Unlock()
 if p.lock==nil{return nil,false,errors.New("sender: closed pool")}
 if !p.headersValid{
  if err:=p.rebuildHeaders();err!=nil{return nil,false,err}
  p.admissionReset=true
 }
 reset:=p.admissionReset
 changes:=p.admissionChanges
 if reset{
  changes=make(map[string]pendingHeader,len(p.headers))
  for k,h:=range p.headers{changes[k]=h}
 }
 p.admissionChanges=make(map[string]pendingHeader)
 p.admissionReset=false
 return changes,reset,nil
}
func(p *Pool) admissionHeader(key string)(pendingHeader,bool){
 p.mu.Lock();defer p.mu.Unlock()
 if !p.headersValid{return pendingHeader{},false}
 h,ok:=p.headers[key];return h,ok
}

type readyItem struct{
 h pendingHeader
 at time.Time
 index int
}
type readyHeap []*readyItem
func(h readyHeap)Len()int{return len(h)}
func(h readyHeap)Less(i,j int)bool{
 if !h[i].at.Equal(h[j].at){return h[i].at.Before(h[j].at)}
 if !h[i].h.staged.Equal(h[j].h.staged){return h[i].h.staged.Before(h[j].h.staged)}
 return h[i].h.key<h[j].h.key
}
func(h readyHeap)Swap(i,j int){h[i],h[j]=h[j],h[i];h[i].index=i;h[j].index=j}
func(h *readyHeap)Push(v any){item:=v.(*readyItem);item.index=len(*h);*h=append(*h,item)}
func(h *readyHeap)Pop()any{
 old:=*h;n:=len(old);item:=old[n-1];old[n-1]=nil;item.index=-1;*h=old[:n-1];return item
}
type readyQueues struct{
 lanes map[string]*readyHeap
 items map[string]*readyItem
}
func newReadyQueues()*readyQueues{return &readyQueues{lanes:make(map[string]*readyHeap),items:make(map[string]*readyItem)}}
func(q *readyQueues)remove(key string){
 item:=q.items[key];if item==nil{return}
 heap.Remove(q.lanes[item.h.d.Stream],item.index);delete(q.items,key)
}
func(q *readyQueues)put(h pendingHeader,at time.Time){
 q.remove(h.key)
 lane:=q.lanes[h.d.Stream];if lane==nil{lane=&readyHeap{};q.lanes[h.d.Stream]=lane}
 item:=&readyItem{h:h,at:at};heap.Push(lane,item);q.items[h.key]=item
}
func(q *readyQueues)take(stream string,now time.Time)(pendingHeader,bool){
 lane:=q.lanes[stream]
 if lane==nil||lane.Len()==0||now.Before((*lane)[0].at){return pendingHeader{},false}
 item:=heap.Pop(lane).(*readyItem);delete(q.items,item.h.key);return item.h,true
}
