package sensorc1

import "time"

// Only the SQL controller owns this state. Compare sustained saturated
// windows, never startup, idle intervals, or a window without enough
// completed transactions. A large transaction is not a stalled worker.
// A growth probe is at most one extra worker per observation interval.
type localBulkSQLFeedback struct{
    at time.Time
    workers int
    records,units int64
    baselineRate float64
    baselineWorkers int
    cooldown time.Time
    degraded int
}
const localBulkSQLProbeInterval=3*time.Second
func(f *localBulkSQLFeedback)observe(now time.Time,workers,busy,pending int,records,units int64)(grow,retire bool){
    if pending<1||busy<workers{
        f.at=time.Time{};f.baselineRate=0;f.baselineWorkers=0;f.degraded=0
        return false,false
    }
    if f.at.IsZero()||workers!=f.workers{
        f.at=now;f.workers=workers;f.records=records;f.units=units
        return f.baselineRate==0&&!now.Before(f.cooldown),false
    }
    duration:=now.Sub(f.at)
    if now.Before(f.cooldown){return false,false}
    if duration<localBulkSQLProbeInterval{return f.baselineRate==0,false}
    completed:=units-f.units
    // During initial ramp-up permit a gradual probe even before the first
    // large unit completes. Once there is a baseline, require evidence
    // of completed work before drawing conclusions about throughput.
    if completed<2{
        if f.baselineRate==0{
            f.at=now;f.records=records;f.units=units
            return true,false
        }
        // A saturated queue and no completed units is not proof of
        // degradation. Permit the existing CPU-gated controller to probe.
        return true,false
    }
    rate:=float64(records-f.records)/duration.Seconds()
    f.at=now;f.records=records;f.units=units
    if rate<=0{return false,false}
    if f.baselineWorkers<workers&&f.baselineRate>0{
        if rate<f.baselineRate*0.90{
            f.degraded++
            if f.degraded<2{return false,false}
            // No claim of causal certainty from an observational sample.
            // Retire cooperatively and allow the next stable window to
            // establish its own baseline before another growth probe.
            f.baselineRate=0;f.baselineWorkers=0;f.degraded=0
            f.cooldown=now.Add(2*localBulkSQLProbeInterval)
            return false,true
        }
        if rate<f.baselineRate*1.03{
            f.degraded=0
            return false,false
        }
    }
    f.degraded=0
    f.baselineRate=rate;f.baselineWorkers=workers
    return true,false
}
