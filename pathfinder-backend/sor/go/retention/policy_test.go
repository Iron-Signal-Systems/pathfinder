package retention

import (
 "testing"
 "time"
)

const approved = `{"fast_days":2,"warm_cutoff_days":7,"cold_expiration_enabled":true,"cold_expiration_days":90}`

func TestExactBoundaries(t *testing.T){
 p,e:=Parse([]byte(approved));if e!=nil{t.Fatal(e)}
 now:=time.Date(2026,12,6,11,0,0,0,time.FixedZone("EST",-5*3600))
 c,e:=p.At(now);if e!=nil{t.Fatal(e)}
 for _,tc:=range []struct{age time.Duration;want Tier}{
 {0,Fast},{48*time.Hour-time.Nanosecond,Fast},{48*time.Hour,Warm},
 {7*24*time.Hour-time.Nanosecond,Warm},{7*24*time.Hour,Cold},
 {90*24*time.Hour-time.Nanosecond,Cold},{90*24*time.Hour,Expired},{91*24*time.Hour,Expired},
 }{
  got,e:=c.ObservationTier(now.Add(-tc.age));if e!=nil||got!=tc.want{t.Fatalf("age %s: got %s, %v; want %s",tc.age,got,e,tc.want)}
 }
 if _,e=c.ObservationTier(now.Add(time.Nanosecond));e==nil{t.Fatal("future observation accepted")}
 p.ColdExpirationEnabled=false;c,e=p.At(now);if e!=nil{t.Fatal(e)}
 got,e:=c.ObservationTier(now.AddDate(0,0,-100));if e!=nil||got!=Cold{t.Fatalf("disabled expiry: %s %v",got,e)}
}

func TestVerifiedClosedCohort(t *testing.T){
 p,e:=Parse([]byte(approved));if e!=nil{t.Fatal(e)}
 now:=time.Date(2026,12,6,16,0,0,0,time.UTC)
 c,e:=p.At(now);if e!=nil{t.Fatal(e)}
 start:=c.ColdBefore.Add(-24*time.Hour)
 for _,tc:=range []struct{end time.Time;verified bool;want Tier;bad bool}{
 {c.ColdBefore,true,Expired,false},
 {c.ColdBefore.Add(time.Nanosecond),true,Cold,false},
 {c.ColdBefore,false,"",true},
 {start,true,"",true},
 {now.Add(time.Second),true,"",true},
 }{
  got,e:=c.ClosedCohortTier(start,tc.end,tc.verified)
  if (e!=nil)!=tc.bad||got!=tc.want{t.Fatalf("cohort end %v: %s %v",tc.end,got,e)}
 }
}

func TestRejectInvalidPolicy(t *testing.T){
 for _,s:=range []string{
 "", "null", "[]", "{}",
 `{"fast_days":2,"warm_cutoff_days":7,"cold_expiration_days":90}`,
 `{"fast_days":2,"warm_cutoff_days":7,"cold_expiration_enabled":null,"cold_expiration_days":90}`,
 `{"fast_days":2,"warm_cutoff_days":2,"cold_expiration_enabled":true,"cold_expiration_days":90}`,
 `{"fast_days":2,"warm_cutoff_days":7,"cold_expiration_enabled":true,"cold_expiration_days":7}`,
 `{"fast_days":0,"warm_cutoff_days":7,"cold_expiration_enabled":true,"cold_expiration_days":90}`,
 `{"fast_days":2,"warm_cutoff_days":7,"cold_expiration_enabled":false,"cold_expiration_days":36501}`,
 `{"fast_days":2,"warm_cutoff_days":7,"cold_expiration_enabled":true,"cold_expiration_days":90,"extra":1}`,
 `{"fast_days":2,"fast_days":3,"warm_cutoff_days":7,"cold_expiration_enabled":true,"cold_expiration_days":90}`,
 approved+" {}",
 }{if _,e:=Parse([]byte(s));e==nil{t.Fatalf("accepted invalid policy %q",s)}}
}

func TestApprovedRedesignRetentionBoundaries(t *testing.T){
 p,e:=Parse([]byte(`{"fast_days":7,"warm_cutoff_days":14,"cold_expiration_enabled":true,"cold_expiration_days":90}`));if e!=nil{t.Fatal(e)}
 now:=time.Date(2026,12,9,9,0,0,0,time.UTC);c,e:=p.At(now);if e!=nil{t.Fatal(e)}
 for _,tc:=range []struct{age time.Duration;want Tier}{
 {0,Fast},{7*24*time.Hour-time.Nanosecond,Fast},{7*24*time.Hour,Warm},{14*24*time.Hour-time.Nanosecond,Warm},{14*24*time.Hour,Cold},{90*24*time.Hour-time.Nanosecond,Cold},{90*24*time.Hour,Expired},
 }{got,e:=c.ObservationTier(now.Add(-tc.age));if e!=nil||got!=tc.want{t.Fatal(tc.age,got,e)}}
 for _,tc:=range []struct{end time.Time;want Tier}{{c.FastBefore,Warm},{c.FastBefore.Add(time.Nanosecond),Fast},{c.WarmBefore,Cold},{c.WarmBefore.Add(time.Nanosecond),Warm},{c.ColdBefore,Expired}}{
 got,e:=c.ClosedCohortTier(tc.end.Add(-24*time.Hour),tc.end,true);if e!=nil||got!=tc.want{t.Fatal(tc.end,got,e)}
 }
}
