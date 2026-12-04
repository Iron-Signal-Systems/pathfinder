package sensorc1

import (
    "testing"
    "time"
)

func TestLocalBulkSQLFeedbackRequiresSustainedWork(t *testing.T){
    var f localBulkSQLFeedback
    now:=time.Unix(1000,0)
    if grow,retire:=f.observe(now,2,1,8,0,0);grow||retire{t.Fatal("idle worker capacity is sufficient")}
    if grow,retire:=f.observe(now,2,2,8,0,0);!grow||retire{t.Fatal("startup must permit CPU-gated ramp")}
    if grow,retire:=f.observe(now.Add(time.Second),2,2,8,0,0);!grow||retire{t.Fatal("startup must not wait for completion window")}
    if grow,retire:=f.observe(now.Add(3*time.Second),2,2,8,100000,2);!grow||retire{t.Fatal("establish baseline and probe")}
    if grow,retire:=f.observe(now.Add(4*time.Second),3,3,8,100000,2);grow||retire{t.Fatal("new worker population needs own window")}
    if grow,retire:=f.observe(now.Add(7*time.Second),3,3,8,100000,2);grow||retire{t.Fatal("long transaction is not proof of degradation")}
    if grow,retire:=f.observe(now.Add(10*time.Second),3,3,8,150000,4);grow||retire{t.Fatal("first degraded window must not retire")}
    if grow,retire:=f.observe(now.Add(13*time.Second),3,3,8,200000,6);grow||!retire{t.Fatal("sustained degradation should retire")}
    if grow,retire:=f.observe(now.Add(14*time.Second),2,2,8,200000,6);grow||retire{t.Fatal("retirement starts a fresh window")}
    if grow,retire:=f.observe(now.Add(17*time.Second),2,2,8,300000,8);grow||retire{t.Fatal("cooldown before retry")}
}

func TestLocalBulkSQLFeedbackRebasesOnHostRecovery(t *testing.T){
    var f localBulkSQLFeedback
    now:=time.Unix(1000,0)
    f.observeWithHeadroom(now,8,8,20,0,0,true)
    f.observeWithHeadroom(now.Add(3*time.Second),8,8,20,90000,12,true)
    if grow,retire:=f.observeWithHeadroom(now.Add(4*time.Second),8,8,20,120000,16,false);grow||retire{t.Fatal("CPU pressure must stop growth without retirement")}
    if grow,retire:=f.observeWithHeadroom(now.Add(10*time.Second),8,8,20,300000,40,true);grow||retire{t.Fatal("recovery must measure fresh baseline")}
    if grow,retire:=f.observeWithHeadroom(now.Add(13*time.Second),8,8,20,420000,56,true);!grow||retire{t.Fatal("fresh saturated baseline must permit controlled probe")}
    if f.baselineRate!=40000||f.baselineWorkers!=8{t.Fatalf("stale baseline: %+v",f)}
}
