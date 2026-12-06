package sensorsor
import "testing"
func TestCandidateRetentionRoster(t *testing.T){
 a,b:=CandidateObservationCohortOrder(),CandidateObservationExpiryOrder()
 if len(a)!=38||len(b)!=len(a)||b[len(b)-1]!="sensor_observation"{t.Fatal(a,b)}
 seen:=map[string]bool{}
 for i,n:=range a{
  if seen[n]||len(n)+9>63||n!=b[len(b)-1-i]{t.Fatal(n)}
  seen[n]=true
 }
 if n,ok:=CandidateObservationLeafBudget(90,90);!ok||n!=3510{t.Fatal(n,ok)}
}
