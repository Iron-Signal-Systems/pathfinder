package retention

import (
 "context"
 "errors"
 "strings"
 "testing"
 "time"
)

const runtimeFixture=`{"retention":{"fast_days":2,"warm_cutoff_days":7,"cold_expiration_enabled":true,"cold_expiration_days":90},"ready_dir":"/mnt/pathfinder-v6-ready","socket":"/tmp","role":"postgres","fast_tablespace":"pg_default","warm_tablespace":"pf_warm","cold_tablespace":"pf_cold","ahead_days":2,"max_moves_per_pass":1,"batch_limit":100,"correlation_batches_per_pass":16,"interval":"10m","pass_timeout":"5m"}`

func TestRuntimeConfig(t *testing.T){
 r,s,i,d,e:=ParseRuntime([]byte(runtimeFixture))
 if e!=nil||r.Role!="postgres"||s.Policy.ColdExpirationDays!=90||i!=10*time.Minute||d!=5*time.Minute{t.Fatalf("runtime config: %+v %+v %v %v %v",r,s,i,d,e)}
 for _,v:=range []string{
 strings.Replace(runtimeFixture,`"ahead_days":2`,`"ahead_days":2,"ahead_days":3`,1),
 strings.Replace(runtimeFixture,`"ahead_days":2`,`"ahead_days":null`,1),
 strings.Replace(runtimeFixture,`"ahead_days":2,`,"",1),
 strings.Replace(runtimeFixture,`"interval":"10m"`,`"interval":"1s"`,1),
 strings.Replace(runtimeFixture,`"pass_timeout":"5m"`,`"pass_timeout":"10m"`,1),
 strings.Replace(runtimeFixture,`"role":"postgres"`,`"role":"postgres host=other"`,1),
 strings.Replace(runtimeFixture,`"socket":"/tmp"`,`"socket":"remote"`,1),
 strings.Replace(runtimeFixture,`"warm_tablespace":"pf_warm"`,`"warm_tablespace":"pg_default"`,1),
 runtimeFixture+"{}",
 }{if _,_,_,_,e=ParseRuntime([]byte(v));e==nil{t.Fatalf("invalid config accepted: %s",v)}}
}

func TestPeriodicOnceAndCancellation(t *testing.T){
 want:=errors.New("fixture failure")
 called,reported:=0,0
 e:=RunPeriodic(context.Background(),time.Hour,time.Minute,true,func(ctx context.Context)error{
  called++;if _,ok:=ctx.Deadline();!ok{t.Fatal("missing work deadline")};return want
 },func(e error){reported++;if !errors.Is(e,want){t.Fatal(e)}})
 if !errors.Is(e,want)||called!=1||reported!=1{t.Fatalf("once: %v %d %d",e,called,reported)}
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 called=0
 e=RunPeriodic(ctx,time.Hour,time.Minute,false,func(context.Context)error{called++;return nil},func(error){cancel()})
 if !errors.Is(e,context.Canceled)||called!=1{t.Fatalf("cancel: %v %d",e,called)}
}

func TestRuntimeExpirationActivation(t *testing.T){
 _,s,_,_,e:=ParseRuntime([]byte(runtimeFixture))
 if e!=nil||s.MaxExpirationsPerPass!=0{t.Fatalf("existing runtime must stay non-destructive: %+v %v",s,e)}
 for _,v:=range []string{"0","1","16"}{
  raw:=strings.Replace(runtimeFixture,`"max_moves_per_pass":1`,`"max_moves_per_pass":1,"max_expirations_per_pass":`+v,1)
  _,s,_,_,e=ParseRuntime([]byte(raw))
  if e!=nil||s.MaxExpirationsPerPass<0||s.MaxExpirationsPerPass>16{t.Fatalf("valid activation %s: %+v %v",v,s,e)}
 }
 for _,v:=range []string{"-1","17","null","true"}{
  raw:=strings.Replace(runtimeFixture,`"max_moves_per_pass":1`,`"max_moves_per_pass":1,"max_expirations_per_pass":`+v,1)
  if _,_,_,_,e=ParseRuntime([]byte(raw));e==nil{t.Fatalf("invalid expiration limit accepted: %s",v)}
 }
}

func TestRuntimeWirelessActivation(t *testing.T){
 r,_,_,_,e:=ParseRuntime([]byte(runtimeFixture));if e!=nil||r.WirelessAdmission{t.Fatal("wireless must default disabled",e)}
 for _,v:=range []string{"true","false"}{
  raw:=strings.Replace(runtimeFixture,`"ahead_days":2`,`"ahead_days":2,"wireless_admission":`+v+`,"max_expirations_per_pass":0`,1)
  r,_,_,_,e=ParseRuntime([]byte(raw));if e!=nil||r.WirelessAdmission!=(v=="true"){t.Fatal(v,e)}
 }
 for _,v:=range []string{"null","1",`"true"`,"true,\"wireless_admission\":false"}{
  raw:=strings.Replace(runtimeFixture,`"ahead_days":2`,`"ahead_days":2,"wireless_admission":`+v,1)
  if _,_,_,_,e=ParseRuntime([]byte(raw));e==nil{t.Fatal("invalid wireless activation",v)}
 }
 raw:=strings.Replace(runtimeFixture,`"ahead_days":2,`,"",1)
 raw=strings.Replace(raw,`"role":"postgres"`,`"role":"postgres","wireless_admission":true`,1)
 if _,_,_,_,e=ParseRuntime([]byte(raw));e==nil{t.Fatal("optional field substituted for mandatory field")}
}
