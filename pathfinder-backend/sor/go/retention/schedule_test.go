package retention

import (
 "testing"
 "time"
)

func TestCandidateMoves(t *testing.T){
 p,e:=Parse([]byte(approved));if e!=nil{t.Fatal(e)}
 now:=time.Date(2026,12,6,16,0,0,0,time.UTC)
 c,e:=p.At(now);if e!=nil{t.Fatal(e)}
 s:=MaintenanceSettings{Policy:p,FastSpace:"pg_default",WarmSpace:"warm",ColdSpace:"cold",AheadDays:2,MaxMovesPerPass:2,BatchLimit:100}
 mk:=func(days int,tier Tier,ok bool)Candidate{
  end:=now.AddDate(0,0,-days)
  return Candidate{Family:"observations",Start:end.AddDate(0,0,-1),End:end,Tier:tier,PlacementOK:ok}
 }
 inv:=Inventory{Candidates:[]Candidate{
  mk(2,Fast,true),mk(3,Warm,true),mk(7,Fast,true),mk(8,Cold,true),mk(90,Cold,true),mk(4,Fast,false),mk(1,Fast,true),
 }}
 moves,due,blocked,e:=candidateMoves(c,inv,s)
 if e!=nil||len(moves)!=2||due!=1||len(blocked)!=1{t.Fatalf("moves=%+v due=%d blocked=%+v err=%v",moves,due,blocked,e)}
 if moves[0].TargetSpace!="cold"||moves[1].TargetSpace!="warm"{t.Fatalf("unexpected movement order: %+v",moves)}
 s.ColdSpace=s.WarmSpace
 if _,_,_,e=candidateMoves(c,inv,s);e==nil{t.Fatal("ambiguous storage mapping accepted")}
}
