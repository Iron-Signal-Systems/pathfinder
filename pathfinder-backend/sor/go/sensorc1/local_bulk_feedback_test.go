package sensorc1

import (
    "testing"
    "time"
)

func TestLocalBulkSQLFeedbackRequiresSustainedWork(t *testing.T){
    var f localBulkSQLFeedback
    now:=time.Unix(1000,0)
    check:=func(sec int,workers,busy,pending int,records,units int64,want bool){
        t.Helper()
        grow,retire:=f.observe(now.Add(time.Duration(sec)*time.Second),workers,busy,pending,records,units)
        if grow!=want||retire{t.Fatalf("t=%d workers=%d busy=%d pending=%d grow=%v retire=%v want=%v",sec,workers,busy,pending,grow,retire,want)}
    }
    check(0,2,1,8,0,0,false)
    check(1,2,1,8,10000,2,true)
    check(2,3,2,8,20000,4,false)
    check(3,3,2,8,30000,6,false) // flat probe; cooldown, no retirement
    check(8,3,2,8,80000,16,false)
    check(9,3,2,8,90000,18,true) // re-probe after bounded cooldown
    check(10,4,3,8,90000,18,false)
    check(11,4,3,8,90000,18,false) // no completions: no speculative growth
    check(12,4,3,0,90000,18,false)
    check(13,4,0,2,90000,18,false) // idle capacity sufficient
    check(14,4,0,2,100000,20,false)
}

func TestLocalBulkSQLFeedbackRebasesOnHostRecovery(t *testing.T){
    var f localBulkSQLFeedback
    now:=time.Unix(1000,0)
    f.observeWithHeadroom(now,8,8,20,0,0,true)
    f.observeWithHeadroom(now.Add(time.Second),8,8,20,30000,12,true)
    if grow,retire:=f.observeWithHeadroom(now.Add(2*time.Second),8,8,20,60000,24,false);grow||retire{t.Fatal("CPU pressure must stop growth without retirement")}
    if grow,retire:=f.observeWithHeadroom(now.Add(10*time.Second),8,7,20,300000,120,true);grow||retire{t.Fatal("recovery must measure fresh baseline")}
    if grow,retire:=f.observeWithHeadroom(now.Add(11*time.Second),8,7,20,340000,136,true);!grow||retire{t.Fatal("fresh baseline with transient idle worker must permit controlled probe")}
    if f.previousRate!=40000||f.previousWorkers!=8{t.Fatalf("stale baseline: %+v",f)}
}

func TestLocalBulkSQLFeedbackIntertransactionGapsCannotStarveGrowth(t *testing.T){
    var f localBulkSQLFeedback
    start:=time.Unix(1000,0)
    workers:=2
    var records,units int64
    for tick:=0;tick<150;tick++{
        // Every third controller observation sees a worker between
        // transactions. The eligible queue remains large throughout.
        busy:=workers
        if tick%3==0{busy--}
        records+=int64(workers)*500
        units+=int64(workers)
        grow,retire:=f.observeWithHeadroom(start.Add(time.Duration(tick)*100*time.Millisecond),workers,busy,100,records,units,true)
        if retire{t.Fatal("productive work retired")}
        if grow&&workers<12{workers++}
    }
    if workers<8{t.Fatalf("persistent queued work starved at %d workers",workers)}
}

func TestLocalBulkSQLFeedbackSparseCompletionsAndQueueGaps(t *testing.T){
    var f localBulkSQLFeedback
    start:=time.Unix(1000,0)
    if grow,_:=f.observe(start,1,1,8,0,0);grow{t.Fatal("unmeasured startup")}
    for i:=1;i<6;i++{
        f.observe(start.Add(time.Duration(i)*time.Second),1,1,0,0,0)
        if grow,_:=f.observe(start.Add(time.Duration(i)*time.Second+100*time.Millisecond),1,1,8,0,0);grow{t.Fatal("premature probe")}
    }
    if grow,retire:=f.observe(start.Add(7*time.Second),1,1,8,0,0);!grow||retire{t.Fatal("sustained demand starved by missing completions")}
}
