package sensorc1

import (
 "context"
 "testing"
)

func TestRetainedReclamationRejectsLegacyMode(t *testing.T){
 e:=RunRetainedStage(context.Background(),RetainedStageOptions{Live:LiveOptions{Side:"reclaim"}})
 if e==nil||e.Error()!="retained reclamation requires native slots; legacy row reclamation is disabled"{t.Fatal("legacy reclamation must fail before opening any connection",e)}
}
