package main
import "testing"
func TestManagedConfigurableRecordTimePolicy(t *testing.T){
 for _,n:=range []int{1,25001,1000000}{
  l:=managedLaneConfig{BatchSafetyBytes:1<<30,BatchRecords:n,RolloverSeconds:300,SyncSeconds:1,ReleaseBytes:2<<30,LinkReleases:true}
  if !l.validBatchPolicy()||l.byteCeiling()!=1<<30{t.Fatal(l)}
  l.BatchRecords=1000001;if l.validBatchPolicy(){t.Fatal("count ceiling ignored")}
  l.BatchRecords=n;l.BatchBytes=4<<20;if l.validBatchPolicy(){t.Fatal("ambiguous byte policy")}
  l.BatchBytes=0;l.PipelineReleases=true;if l.validBatchPolicy(){t.Fatal("large member admitted to legacy pipeline")}
 }
}
