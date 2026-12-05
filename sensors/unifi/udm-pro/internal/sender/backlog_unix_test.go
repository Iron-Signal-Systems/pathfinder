//go:build linux || freebsd || darwin

package sender
import("testing";"time")
func TestBacklogPressureIsReportingOnly(t *testing.T){
 p:=BacklogPolicy{Target:12*time.Hour,WarningPercent:75,CriticalPercent:90}
 if e:=p.Validate();e!=nil{t.Fatal(e)}
 now:=time.Now().UTC();old:=now.Add(-13*time.Hour)
 st:=ServiceStatus{StartedAt:now.Add(-time.Hour),ObservedAt:now,SnapshotComplete:true,Containers:&ContainerStatus{LogicalBytes:15<<30,LimitBytes:20<<30},Lanes:[]LaneStatus{{ReleaseBytes:64<<20,OldestReleaseAt:&old}}}
 b:=buildBacklogStatus(st,p,1<<30,nil,nil)
 if b.State!="critical"||b.OldestCustodySeconds!=13*3600||b.PoolAvailableBytes!=5<<30||b.RawReleaseBytes!=64<<20||b.TargetCapacityEstimateBytes==nil||*b.TargetCapacityEstimateBytes!=12*float64(1<<30){t.Fatal(b)}
 st.Lanes=nil;b=buildBacklogStatus(st,p,0,nil,nil)
 if b.State!="warning"||b.ObservedStagingBytesPerHour!=nil{t.Fatal(b)}
 st.SnapshotComplete=false;b=buildBacklogStatus(st,p,1<<30,nil,nil)
 if b.State!="unknown"||b.EstimatedAdditionalPoolHours!=nil{t.Fatal(b)}
 st.SnapshotComplete=true;st.Containers.LogicalBytes=1;st.Lanes=[]LaneStatus{{LastHandoffError:"pool_capacity"}}
 b=buildBacklogStatus(st,p,1<<30,nil,nil)
 if b.State!="critical"||b.EstimatedAdditionalPoolHours!=nil{t.Fatal(b)}
 p.CriticalPercent=50;if p.Validate()==nil{t.Fatal("invalid thresholds")}
}
