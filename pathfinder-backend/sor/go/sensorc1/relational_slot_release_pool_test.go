package sensorc1

import (
 "testing"
 "sync"
)

// Each physical slot has at most one queued/running release, even across
// generation refreshes. Other slots remain independently dispatchable.
func TestRetainedContinuousNativeReleaseClaims(t *testing.T){
 var s nativeReleaseClaims
 var wg sync.WaitGroup
 var won int
 var mu sync.Mutex
 for i:=0;i<32;i++{wg.Add(1);go func(){defer wg.Done();if s.claim(1){mu.Lock();won++;mu.Unlock()}}()}
 wg.Wait()
 if won!=1{t.Fatalf("duplicate release claims: %d",won)}
 for slot:=2;slot<=4;slot++{if !s.claim(slot){t.Fatal("distinct slot blocked",slot)}}
 s.finish(1,123,false);s.finish(2,0,true);s.finish(3,456,false);s.finish(4,789,false)
 p:=s.take();if p.Slots!=3||p.Records!=1368||p.Deferred!=1{t.Fatalf("bad release report: %+v",p)}
 if p=s.take();p.Slots!=0||p.Records!=0||p.Deferred!=0{t.Fatal("duplicate report",p)}
 if !s.claim(1){t.Fatal("slot not reusable")}
}
