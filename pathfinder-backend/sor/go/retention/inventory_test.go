package retention

import (
 "testing"
 "time"
)

func TestGroupActualBounds(t *testing.T){
 lo:=time.Date(2026,12,1,0,0,0,0,time.UTC)
 hi:=lo.AddDate(0,0,1)
 cl:=lo.Add(5*time.Hour)
 ch:=hi.Add(5*time.Hour)
 spaces:=map[string]Tier{"pg_default":Fast,"pf_warm":Warm,"pf_cold":Cold}
 rows:=[]leaf{
 {"sensor_observation","obs",&lo,&hi,"pg_default",true},
 {"sensor_dns_question","questions",&lo,&hi,"pg_default",true},
 {"sensor_dns_record","records",&lo,&hi,"pg_default",true},
 {"sensor_enrichment_name","names",&lo,&hi,"pg_default",true},
 {"sensor_conntrack_event","conntrack",&cl,&ch,"pf_warm",true},
 {"sensor_conntrack_event","fallback",nil,nil,"pg_default",true},
 }
 got,e:=groupLeaves(rows,spaces)
 if e!=nil||len(got.Candidates)!=2||len(got.Unclassified)!=1{t.Fatalf("%+v %v",got,e)}
 a,b:=got.Candidates[0],got.Candidates[1]
 if !a.PlacementOK||a.Tier!=Fast||len(a.Members)!=4||a.BatchCheckPerformed||a.Batches.Verified{t.Fatalf("observation: %+v",a)}
 if !b.PlacementOK||b.Tier!=Warm||!b.Start.Equal(cl)||b.BatchCheckPerformed{t.Fatalf("conntrack: %+v",b)}
 for _,change:=range []func([]leaf)[]leaf{
  func(r []leaf)[]leaf{return append(r[:2],r[3:]...)},
  func(r []leaf)[]leaf{r[2].space="pf_cold";return r},
  func(r []leaf)[]leaf{r[2].aligned=false;return r},
  func(r []leaf)[]leaf{r[2].space="unknown";return r},
 }{
  copyRows:=append([]leaf(nil),rows...)
  got,e=groupLeaves(change(copyRows),spaces)
  if e!=nil||len(got.Candidates)!=2||got.Candidates[0].PlacementOK{t.Fatalf("incomplete or mixed cohort accepted: %+v %v",got,e)}
 }
 if _,e=groupLeaves(append(rows,rows[0]),spaces);e==nil{t.Fatal("duplicate leaf accepted")}
}
