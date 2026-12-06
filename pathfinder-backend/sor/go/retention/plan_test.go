package retention

import (
 "testing"
 "time"
)

func TestPlan(t *testing.T){
 p,e:=Parse([]byte(approved));if e!=nil{t.Fatal(e)}
 now:=time.Date(2026,12,6,16,0,0,0,time.UTC)
 c,e:=p.At(now);if e!=nil{t.Fatal(e)}
 mk:=func(id string,days int,tier Tier)Cohort{
  end:=now.AddDate(0,0,-days)
  return Cohort{ID:id,Start:end.Add(-time.Hour),End:end,Tier:tier,Verified:true,Complete:true}
 }
 rows:=[]Cohort{mk("warm",2,Fast),mk("cold",7,Warm),mk("expired",90,Cold),mk("catch-up",15,Fast),mk("recent",1,Fast),mk("blocked",91,Cold),mk("incomplete",95,Cold),mk("no-reheat",1,Cold),mk("open",-1,Fast)}
 rows[5].Verified=false
 rows[6].Complete=false
 got,e:=BuildPlan(c,rows,3);if e!=nil{t.Fatal(e)}
 want:=[]string{"expired","catch-up","cold"}
 if len(got.Actions)!=len(want){t.Fatalf("actions: %+v",got.Actions)}
 for i,id:=range want{if got.Actions[i].CohortID!=id{t.Fatalf("action %d: %+v",i,got.Actions[i])}}
 if len(got.Blocked)!=3||got.Blocked[0]!="blocked"||got.Blocked[1]!="incomplete"||got.Blocked[2]!="open"{t.Fatalf("blocked: %+v",got.Blocked)}
 p.ColdExpirationEnabled=false;c,e=p.At(now);if e!=nil{t.Fatal(e)}
 got,e=BuildPlan(c,rows,100);if e!=nil{t.Fatal(e)}
 for _,a:=range got.Actions{if a.To==Expired{t.Fatal("disabled expiration planned")}}
 if _,e=BuildPlan(c,append(rows,rows[0]),100);e==nil{t.Fatal("duplicate cohort accepted")}
 if _,e=BuildPlan(c,rows,0);e==nil{t.Fatal("invalid limit accepted")}
}
