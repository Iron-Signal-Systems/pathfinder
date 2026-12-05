package sensorc1

import "testing"

func TestLiveWorkerBounds(t *testing.T){
 for _,tc:=range []struct{o LiveOptions;valid bool;min,max int}{
  {LiveOptions{Workers:2},true,2,2},
  {LiveOptions{MinWorkers:1,MaxWorkers:16},true,1,16},
  {LiveOptions{MinWorkers:3,MaxWorkers:3},true,3,3},
  {LiveOptions{},false,0,0},
  {LiveOptions{Workers:17},false,0,0},
  {LiveOptions{MinWorkers:0,MaxWorkers:16},false,0,0},
  {LiveOptions{MinWorkers:5,MaxWorkers:4},false,0,0},
  {LiveOptions{MinWorkers:1,MaxWorkers:17},false,0,0},
  {LiveOptions{Workers:2,MinWorkers:1,MaxWorkers:16},false,0,0},
 }{
  lo,hi,ok:=liveWorkerBounds(tc.o)
  if ok!=tc.valid||(ok&&(lo!=tc.min||hi!=tc.max)){t.Fatalf("bounds %+v: %d %d %t",tc.o,lo,hi,ok)}
 }
}
