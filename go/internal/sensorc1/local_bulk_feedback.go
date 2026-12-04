package sensorc1

import "time"

// Growth is an admission decision, not a requirement that every worker
// be busy at the instant of a timer tick. The outer controller measures
// eligible queue demand and host CPU headroom. Pace SQL probes and use
// measured throughput to lengthen the interval when a probe is unhelpful.
// Never permanently veto growth on an old sample, and never retire
// productive workers as a consequence of a throughput comparison.
type localBulkSQLFeedback struct {
    at time.Time
    workers int
    records, units int64
    previousRate float64
    previousWorkers int
    nextProbe time.Time
}

const (
    localBulkSQLProbeInterval = time.Second
    localBulkSQLSlowProbeInterval = 6*time.Second
)

func(f *localBulkSQLFeedback)observeWithHeadroom(now time.Time,workers,busy,pending int,records,units int64,headroom bool)(grow,retire bool){
    if !headroom {
        // CPU recovery establishes a new operating regime. Do not
        // require a multi-second perfectly busy window before probing.
        *f=localBulkSQLFeedback{}
        return false,false
    }
    return f.observe(now,workers,busy,pending,records,units)
}

func(f *localBulkSQLFeedback)observe(now time.Time,workers,busy,pending int,records,units int64)(grow,retire bool){
    if workers<1 || pending<1 {
        *f=localBulkSQLFeedback{}
        return false,false
    }
    if f.at.IsZero() || workers!=f.workers {
        f.at=now;f.workers=workers;f.records=records;f.units=units
        // Let each changed population run for at least one sample.
        if f.nextProbe.IsZero() || f.nextProbe.Before(now.Add(localBulkSQLProbeInterval)){
            f.nextProbe=now.Add(localBulkSQLProbeInterval)
        }
    }
    // Idle capacity can consume part of the queue, but a momentary
    // inter-transaction gap is NOT grounds for resetting the baseline.
    if pending<=workers-busy || now.Before(f.nextProbe){return false,false}
    elapsed:=now.Sub(f.at)
    if elapsed<localBulkSQLProbeInterval{return false,false}
    if units-f.units<2 {
        // Long transactions do not establish a reliable rate; retry at
        // bounded intervals rather than start more connections blindly.
        f.nextProbe=now.Add(localBulkSQLProbeInterval)
        return false,false
    }
    rate:=float64(records-f.records)/elapsed.Seconds()
    if rate<=0 {
        f.nextProbe=now.Add(localBulkSQLProbeInterval)
        return false,false
    }
    if f.previousWorkers>0 && workers>f.previousWorkers && rate<f.previousRate*1.03 {
        // A flat/negative probe delays another probe, but cannot lock the
        // pool forever at a low population. Rebase to observed capacity.
        f.previousRate=rate;f.previousWorkers=workers
        f.at=now;f.records=records;f.units=units
        f.nextProbe=now.Add(localBulkSQLSlowProbeInterval)
        return false,false
    }
    f.previousRate=rate;f.previousWorkers=workers
    f.at=now;f.records=records;f.units=units
    f.nextProbe=now.Add(localBulkSQLProbeInterval)
    return true,false
}
