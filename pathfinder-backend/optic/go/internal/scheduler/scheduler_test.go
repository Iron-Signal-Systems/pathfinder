package scheduler

import (
 "sync"
 "testing"
 "time"
)
var base=time.Date(2026,12,5,0,0,0,0,time.UTC)
func c(key string,due time.Time)Collection{return Collection{key,time.Hour,time.Minute,due}}
func TestIndependentRetry(t *testing.T){
 s,err:=New([]Collection{c("b",base),c("a",base),c("later",base.Add(10*time.Minute))},2);if err!=nil{t.Fatal(err)}
 l:=s.Take(base);if len(l)!=2||l[0].Key!="a"||l[1].Key!="b"{t.Fatal(l)}
 if _,ok:=s.NextWake();ok{t.Fatal("full dispatcher should not poll")}
 next,err:=s.Complete(l[0],base,false);if err!=nil||!next.Equal(base.Add(time.Minute)){t.Fatal(next,err)}
 if got:=s.Take(base);len(got)!=0{t.Fatal(got)}
 retry:=s.Take(next);if len(retry)!=1||retry[0].Key!="a"{t.Fatal(retry)}
 if _,err=s.Complete(l[0],next,true);err==nil{t.Fatal("accepted stale lease")}
 if _,err=s.Complete(l[1],next,true);err!=nil{t.Fatal(err)}
 if _,err=s.Complete(retry[0],next,true);err!=nil{t.Fatal(err)}
 w,ok:=s.NextWake();if !ok||!w.Equal(base.Add(10*time.Minute)){t.Fatal(w,ok)}
}
func TestPauseAndShrink(t *testing.T){
 s,_:=New([]Collection{c("a",base),c("b",base),c("c",base)},2)
 l:=s.Take(base);if len(l)!=2{t.Fatal(l)}
 if err:=s.SetLimit(0);err!=nil{t.Fatal(err)};if len(s.Take(base))!=0{t.Fatal("paused dispatch")}
 if _,err:=s.Complete(l[0],base,true);err!=nil{t.Fatal(err)}
 if err:=s.SetLimit(1);err!=nil{t.Fatal(err)};if len(s.Take(base))!=0{t.Fatal("over limit")}
 if _,err:=s.Complete(l[1],base,true);err!=nil{t.Fatal(err)}
 l=s.Take(base);if len(l)!=1||l[0].Key!="c"{t.Fatal(l)}
}
func TestConcurrentTake(t *testing.T){
 s,_:=New([]Collection{c("a",base),c("b",base),c("c",base)},2)
 var wg sync.WaitGroup;out:=make(chan Lease,32)
 for i:=0;i<16;i++{wg.Add(1);go func(){defer wg.Done();for _,l:=range s.Take(base){out<-l}}()};wg.Wait();close(out)
 seen:=map[string]bool{};for l:=range out{if seen[l.Key]{t.Fatal("duplicate lease")};seen[l.Key]=true};if len(seen)!=2{t.Fatal(seen)}
}
func TestInvalidSchedule(t *testing.T){
 for _,v:=range [][]Collection{{c("a",base),c("a",base)},{c("",base)},{c("a",time.Time{})},{{"a",time.Second,time.Second,base}}}{if _,err:=New(v,1);err==nil{t.Fatal("accepted invalid schedule")}}
 if _,err:=New(nil,17);err==nil{t.Fatal("accepted invalid limit")}
}
func TestLeaseScopeAndLimit(t *testing.T){
 a,_:=New([]Collection{c("a",base)},1);b,_:=New([]Collection{c("a",base)},1)
 l:=a.Take(base.Add(time.Minute))[0];b.Take(base)
 if _,err:=b.Complete(l,base.Add(time.Minute),true);err==nil{t.Fatal("accepted foreign lease")}
 if _,err:=a.Complete(l,base,true);err==nil{t.Fatal("accepted completion before dispatch")}
 if err:=a.SetLimit(2);err==nil{t.Fatal("exceeded configured maximum")}
 if _,err:=a.Complete(l,base.Add(time.Minute),true);err!=nil{t.Fatal(err)}
}

func TestResolveDurableSchedule(t *testing.T){
 s,e:=New([]Collection{{Key:"one",Interval:time.Hour,Retry:time.Minute,Due:base},{Key:"two",Interval:time.Hour,Retry:time.Minute,Due:base}},2);if e!=nil{t.Fatal(e)}
 if e=s.SetLimit(0);e!=nil||!s.Pending(base){t.Fatal("paused scheduler hid due work",e)}
 if e=s.SetLimit(2);e!=nil{t.Fatal(e)}
 l:=s.Take(base);if len(l)!=2{t.Fatal(l)}
 due:=base.Add(17*time.Minute)
 if e=s.Resolve(l[0],due);e!=nil{t.Fatal(e)}
 if e=s.Resolve(l[1],time.Time{});e!=nil{t.Fatal(e)}
 if e=s.Resolve(l[0],base);e==nil{t.Fatal("accepted stale resolution")}
 if s.Pending(base)||len(s.Take(base))!=0{t.Fatal("early dispatch")}
 next,ok:=s.NextWake();if !ok||!next.Equal(due){t.Fatal(next,ok)}
 l=s.Take(due);if len(l)!=1||l[0].Key!="one"{t.Fatal(l)}
}
