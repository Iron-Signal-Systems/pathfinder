package budget

import (
 "sync"
 "testing"
 "time"
)

var now=time.Date(2026,12,5,0,0,0,0,time.UTC)
func fixture(t *testing.T)*Budget{t.Helper();b,e:=New(Limits{1000,300,400,100,90,time.Minute});if e!=nil{t.Fatal(e)};if e=b.Refresh(Sample{now,200,50,50,700});e!=nil{t.Fatal(e)};return b}
func TestConcurrentReservations(t *testing.T){b:=fixture(t);var wg sync.WaitGroup;out:=make(chan Lease,16);for i:=0;i<16;i++{wg.Add(1);go func(){defer wg.Done();if l,e:=b.Reserve(now,Request{100,100,10});e==nil{out<-l}}()};wg.Wait();close(out);n:=0;for l:=range out{n++;if e:=b.Settle(l);e!=nil{t.Fatal(e)}};if n!=2{t.Fatal(n)};if _,e:=b.Reserve(now,Request{100,100,10});e==nil{t.Fatal("reused unreconciled capacity")}}
func TestRefreshAndLeaseSafety(t *testing.T){b:=fixture(t);l,e:=b.Reserve(now,Request{100,100,10});if e!=nil{t.Fatal(e)};s:=Sample{now.Add(time.Second),200,50,50,700};if b.Refresh(s)==nil{t.Fatal("refreshed while active")};if fixture(t).Settle(l)==nil{t.Fatal("accepted foreign lease")};if e=b.Settle(l);e!=nil{t.Fatal(e)};if b.Settle(l)==nil{t.Fatal("accepted stale lease")};if e=b.Refresh(s);e!=nil{t.Fatal(e)};if b.Refresh(s)==nil{t.Fatal("accepted stale sample")};if _,e=b.Reserve(s.At,Request{200,200,10});e!=nil{t.Fatal(e)}}
func TestAdmissionLimits(t *testing.T){for _,r:=range []Request{{251,1,1},{1,351,1},{1,1,601},{0,1,1},{1,1,0},{maxBytes,1,1}}{if _,e:=fixture(t).Reserve(now,r);e==nil{t.Fatal("accepted invalid reservation",r)}};b:=fixture(t);b.Pause(true);if _,e:=b.Reserve(now,Request{1,1,1});e==nil{t.Fatal("accepted paused work")};b.Pause(false);if _,e:=b.Reserve(now.Add(2*time.Minute),Request{1,1,1});e==nil{t.Fatal("accepted stale sample")};if _,e:=b.Reserve(now.Add(-time.Second),Request{1,1,1});e==nil{t.Fatal("accepted future sample")}}
func TestParentPressure(t *testing.T){b:=fixture(t);if e:=b.Refresh(Sample{now.Add(time.Second),895,50,50,1000});e!=nil{t.Fatal(e)};if _,e:=b.Reserve(now.Add(time.Second),Request{2,2,2});e==nil{t.Fatal("exceeded parent ceiling")}}
func TestPoolReserve(t *testing.T){b:=fixture(t);if e:=b.Refresh(Sample{now.Add(time.Second),200,50,50,120});e!=nil{t.Fatal(e)};if _,e:=b.Reserve(now.Add(time.Second),Request{10,10,1});e==nil{t.Fatal("consumed pool reserve")}}

func TestMeasuredAvailability(t *testing.T){
 b:=fixture(t);at:=now.Add(time.Second)
 if e:=b.RefreshMeasured(Sample{at,200,50,50,700},Availability{200,80,130});e!=nil{t.Fatal(e)}
 for _,r:=range []Request{{81,1,1},{1,131,1},{80,120,1}}{if _,e:=b.Reserve(at,r);e==nil{t.Fatal("exceeded dataset availability",r)}}
 l,e:=b.Reserve(at,Request{50,80,10});if e!=nil{t.Fatal(e)}
 if e=b.Settle(l);e!=nil{t.Fatal(e)}
 if _,e=b.Reserve(at,Request{31,1,1});e==nil{t.Fatal("reused unconfirmed free space")}
 if e=b.RefreshMeasured(Sample{at.Add(time.Second),200,50,50,700},Availability{200,-1,130});e==nil{t.Fatal("accepted invalid measurement")}
}
