package healthhistory

import(
 "testing"
 "time"
 "encoding/json"
)

func TestExplicitLifecycleWithholdsStoppedCoverage(t *testing.T){
 started:=time.Now().UTC().Add(-time.Minute)
 before:=reportForTest(started,started.Add(10*time.Second),10,0,0,0,0)
 after:=reportForTest(started,started.Add(20*time.Second),10,0,0,0,0)
 before.Conntrack=conntrackStatsForTest(started,0,0,0,0,0)
 after.Conntrack=before.Conntrack
 states:=func(state string,since time.Time)[]ProducerLifecycle{
  return []ProducerLifecycle{{Stream:"observations",State:state,Since:since},{Stream:"conntrack",State:state,Since:since}}
 }
 before.ProducerLifecycle=states(ProducerRunning,started)
 after.ProducerLifecycle=states(ProducerRunning,started)
 at:=started.Add(15*time.Second)
 check:=func(want string){
  t.Helper()
  index:=&Index{reports:[]Report{before,after}}
  if got:=index.Qualify(at,"eth8","br0");got.Status!=want{t.Fatal("capture",got)}
  if got:=index.QualifyConntrack(at);got.Status!=want{t.Fatal("conntrack",got)}
 }
 check(QualificationHealthy)
 for _,state:=range []string{ProducerStopped,ProducerFailed,ProducerStarting}{
  after.ProducerLifecycle=states(state,started.Add(12*time.Second))
  check(QualificationInsufficient)
 }
 after.ProducerLifecycle=states(ProducerRunning,started.Add(12*time.Second))
 check(QualificationInsufficient)
 after.ProducerLifecycle=[]ProducerLifecycle{{Stream:"health",State:ProducerRunning,Since:started}}
 check(QualificationInsufficient)
 after.ProducerLifecycle=states(ProducerRunning,started)
 after.ProducerLifecycle=append(after.ProducerLifecycle,after.ProducerLifecycle...)
 check(QualificationInsufficient)
 after.ProducerLifecycle=nil;before.ProducerLifecycle=nil
 check(QualificationHealthy)
}
func TestLifecycleJSONRoundTrip(t *testing.T){
 now:=time.Now().UTC()
 r:=Report{ObservedAt:now,ProducerLifecycle:[]ProducerLifecycle{{Stream:"observations",State:ProducerFailed,Since:now,PressureRetries:7,PressureExpired:2}}}
 b,err:=json.Marshal(r);if err!=nil{t.Fatal(err)}
 var restored Report
 if err=json.Unmarshal(b,&restored);err!=nil{t.Fatal(err)}
 if len(restored.ProducerLifecycle)!=1||restored.ProducerLifecycle[0]!=r.ProducerLifecycle[0]{t.Fatal(restored)}
}
