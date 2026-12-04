package sensorc1

import "time"

// The existing CPU/queue controller handles startup. Only constrain growth
// after a stable saturated window supplies a usable completion baseline.
// Never infer degradation merely from absence of completions.
type localBulkSQLFeedback struct{
    at time.Time
    workers int
    records,units int64
    baselineRate float64
    baselineWorkers int
    cooldown time.Time
    degraded int
    needsRebase bool
}
const localBulkSQLProbeInterval=3*time.Second
// CPU pressure changes the environment in which throughput was sampled.
// Re-establish a saturated baseline on recovery instead of comparing
// a receiver-contended window with the now-available server capacity.
func(f *localBulkSQLFeedback)observeWithHeadroom(now time.Time,workers,busy,pending int,records,units int64,headroom bool)(bool,bool){
    if !headroom{
        *f=localBulkSQLFeedback{needsRebase:true}
        return false,false
    }
    return f.observe(now,workers,busy,pending,records,units)
}
func(f *localBulkSQLFeedback)observe(now time.Time,workers,busy,pending int,records,units int64)(grow,retire bool){
    if pending<1||busy<workers{
        f.at=time.Time{};f.baselineRate=0;f.baselineWorkers=0;f.degraded=0
        return false,false
    }
    if f.at.IsZero()||workers!=f.workers{
        f.at=now;f.workers=workers;f.records=records;f.units=units;f.degraded=0
    }
    if now.Before(f.cooldown){return false,false}
    duration:=now.Sub(f.at)
    if f.baselineRate==0 && !f.needsRebase && duration<localBulkSQLProbeInterval{return true,false}
    if duration<localBulkSQLProbeInterval{return false,false}
    if units-f.units<2{
        // No reliable throughput sample. Keep the existing queue/CPU
        // gate available during startup; with a baseline, do not retire
        // or launch repeated probes on a long in-flight transaction.
        return f.baselineRate==0&&!f.needsRebase,false
    }
    rate:=float64(records-f.records)/duration.Seconds()
    f.at=now;f.records=records;f.units=units
    if rate<=0{return false,false}
    if f.baselineWorkers<workers&&f.baselineRate>0{
        if rate<f.baselineRate*0.90{
            f.degraded++
            if f.degraded<2{return false,false}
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
    f.baselineRate=rate;f.baselineWorkers=workers;f.needsRebase=false
    return true,false
}
