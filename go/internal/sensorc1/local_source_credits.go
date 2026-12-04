package sensorc1

import (
    "context"
    "errors"
    "sync"
)

// The READY source has exact original byte/record sizes before it reads
// or projects anything. Reserve those credits once and carry them through
// preparation, admission, open groups, queued groups, and SQL commit.
// Projected byte estimates are a separate downstream accounting domain;
// they are not Go heap measurements.
type localSourceCredits struct {
    mu sync.Mutex
    records,bytes int
    peakRecords,peakBytes int
    maxRecords,maxBytes int
    changed chan struct{}
}

func newLocalSourceCredits(records,bytes int)*localSourceCredits{
    return &localSourceCredits{maxRecords:records,maxBytes:bytes,changed:make(chan struct{})}
}
func(c *localSourceCredits)reserve(ctx context.Context,records,bytes int)error{
    if records<1||bytes<1||records>c.maxRecords||bytes>c.maxBytes{return errors.New("C1 source credit: invalid original size")}
    for{
        if err:=ctx.Err();err!=nil{return err}
        c.mu.Lock()
        if records<=c.maxRecords-c.records&&bytes<=c.maxBytes-c.bytes{
            c.records+=records;c.bytes+=bytes
            c.peakRecords=max(c.peakRecords,c.records)
            c.peakBytes=max(c.peakBytes,c.bytes)
            c.mu.Unlock()
            return nil
        }
        changed:=c.changed;c.mu.Unlock()
        select{case <-ctx.Done():return ctx.Err();case <-changed:}
    }
}
func(c *localSourceCredits)release(records,bytes int)error{
    c.mu.Lock();defer c.mu.Unlock()
    if records<1||bytes<1||records>c.records||bytes>c.bytes{return errors.New("C1 source credit: invalid release")}
    c.records-=records;c.bytes-=bytes
    close(c.changed);c.changed=make(chan struct{})
    return nil
}
func(c *localSourceCredits)snapshot()(records,bytes,peakRecords,peakBytes int){
    c.mu.Lock();defer c.mu.Unlock()
    return c.records,c.bytes,c.peakRecords,c.peakBytes
}
