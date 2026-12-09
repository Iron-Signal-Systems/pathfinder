package bluetooth

import (
 "context"
 "errors"
 "reflect"
 "testing"
 "time"
)

type fakeSession struct { close func(context.Context)error }
func (f fakeSession) Close(ctx context.Context)error{return f.close(ctx)}

func TestScheduleSerialWindowsAndCancellation(t *testing.T){
 ctx,cancel:=context.WithCancel(context.Background())
 defer cancel()
 s:=Schedule{LEWindow:10*time.Second,ClassicWindow:5*time.Second,IdleWindow:2*time.Second,OperationTimeout:time.Second}
 var events []string
 active:=false
 open:=func(ctx context.Context,m Mode)(Session,error){
  if active{t.Fatal("overlapping discovery")}
  if _,ok:=ctx.Deadline();!ok{t.Fatal("unbounded start")}
  active=true;events=append(events,"open:"+string(m))
  return fakeSession{func(clean context.Context)error{
   if clean.Err()!=nil{t.Fatal("cleanup inherited cancellation")}
   if _,ok:=clean.Deadline();!ok{t.Fatal("unbounded cleanup")}
   active=false;events=append(events,"close:"+string(m));return nil
  }},nil
 }
 err:=s.run(ctx,open,func(ctx context.Context,d time.Duration)error{
  events=append(events,d.String())
  if d==2*time.Second{cancel();return ctx.Err()}
  return nil
 })
 want:=[]string{"open:le","10s","close:le","open:bredr","5s","close:bredr","2s"}
 if err!=nil||active||!reflect.DeepEqual(events,want){t.Fatalf("%v %v",events,err)}
}
func TestScheduleCleanupAfterCancellation(t *testing.T){
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 s:=Schedule{LEWindow:time.Second,OperationTimeout:time.Second}
 closed:=false
 err:=s.run(ctx,func(context.Context,Mode)(Session,error){
  return fakeSession{func(c context.Context)error{closed=c.Err()==nil;return nil}},nil
 },func(c context.Context,_ time.Duration)error{cancel();return c.Err()})
 if err!=nil||!closed{t.Fatalf("closed=%t err=%v",closed,err)}
}
func TestScheduleFailureAndDisabledTransport(t *testing.T){
 marker:=errors.New("controller unavailable")
 s:=Schedule{ClassicWindow:time.Second,OperationTimeout:time.Second}
 n:=0
 err:=s.run(context.Background(),func(_ context.Context,m Mode)(Session,error){
  n++;if m!=Classic{t.Fatal(m)};return nil,marker
 },func(context.Context,time.Duration)error{t.Fatal("unexpected wait");return nil})
 if !errors.Is(err,marker)||n!=1{t.Fatalf("%d %v",n,err)}
 err=s.run(context.Background(),func(context.Context,Mode)(Session,error){
  return fakeSession{func(context.Context)error{return marker}},nil
 },func(context.Context,time.Duration)error{return nil})
 if !errors.Is(err,marker){t.Fatal(err)}
}
func TestScheduleInvalid(t *testing.T){
 for _,s:=range []Schedule{{},{LEWindow:time.Second},{LEWindow:-1,ClassicWindow:time.Second,OperationTimeout:time.Second},{LEWindow:25*time.Hour,OperationTimeout:time.Second}}{
  if s.Validate()==nil{t.Fatalf("accepted %+v",s)}
 }
}
