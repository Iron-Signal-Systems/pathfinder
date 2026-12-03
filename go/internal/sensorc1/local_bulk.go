package sensorc1

// A group is scheduling metadata over existing immutable batch plans.
// Do not combine source identities or allocate a second copy of evidence.
import (
    "errors"
    "fmt"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/go/internal/sensorsor"
)

const (
    localBulkTargetRecords = 250000
    localBulkMaxSourceBytes = 64 << 20
    localBulkMaxProjectedBytes = 128 << 20
    localBulkMaxOriginals = 1000
    localBulkMaxAge = time.Second
    localBulkCopyMaxRows = 32768
)

type localBulkLimits struct {
    Records, SourceBytes, ProjectedBytes, Originals int
    Age time.Duration
}

func defaultLocalBulkLimits()localBulkLimits{
    return localBulkLimits{localBulkTargetRecords,localBulkMaxSourceBytes,localBulkMaxProjectedBytes,localBulkMaxOriginals,localBulkMaxAge}
}

func(l localBulkLimits)validate()error{
    if l.Records<1||l.Records>localBulkTargetRecords||
        l.SourceBytes<1||l.SourceBytes>localBulkMaxSourceBytes||
        l.ProjectedBytes<1||l.ProjectedBytes>localBulkMaxProjectedBytes||
        l.Originals<1||l.Originals>localBulkMaxOriginals||
        l.Age<=0||l.Age>localBulkMaxAge{
        return errors.New("C1 bulk: invalid bounded group limits")
    }
    return nil
}

type localBulkGroup struct {
    limits localBulkLimits
    plans []sensorsor.BatchSQL
    ids map[string]struct{}
    records,sourceBytes,projectedBytes int
    first time.Time
}

func newLocalBulkGroup(l localBulkLimits)(*localBulkGroup,error){
    if err:=l.validate();err!=nil{return nil,err}
    return &localBulkGroup{limits:l,ids:make(map[string]struct{})},nil
}

// This is an estimated encoded byte budget, not a bound on actual heap RSS.
func localBulkProjectedBytes(b sensorsor.BatchSQL,limit int)(int,error){
    total:=0
    for _,table:=range b.Evidence.Tables{
        if table==nil{return 0,errors.New("C1 bulk: nil projected table")}
        for i:=0;i<table.RowCount();i++{
            n:=localCopyRowBytes(table,i)
            if n<1||n>localCopyMaxBytes||n>limit-total{return 0,errors.New("C1 bulk: original exceeds projected byte bounds")}
            total+=n
        }
    }
    return total,nil
}

func(g *localBulkGroup)due(now time.Time)bool{
    return len(g.plans)>0&&(!now.Before(g.first.Add(g.limits.Age))||
        g.records>=g.limits.Records||g.sourceBytes>=g.limits.SourceBytes||
        g.projectedBytes>=g.limits.ProjectedBytes||len(g.plans)>=g.limits.Originals)
}

// false,nil means release the current group and retry the unchanged input.
func(g *localBulkGroup)tryAdd(b sensorsor.BatchSQL,now time.Time)(bool,error){
    if now.IsZero(){return false,errors.New("C1 bulk: missing admission time")}
    if err:=b.Validate();err!=nil{return false,err}
    if _,ok:=g.ids[b.BatchUUID];ok{return false,errors.New("C1 bulk: duplicate original batch identity")}
    if b.Evidence.Count>g.limits.Records||b.Bytes>g.limits.SourceBytes{return false,errors.New("C1 bulk: original exceeds group record/source byte bounds")}
    projected,err:=localBulkProjectedBytes(b,g.limits.ProjectedBytes);if err!=nil{return false,err}
    if g.due(now)||b.Evidence.Count>g.limits.Records-g.records||
        b.Bytes>g.limits.SourceBytes-g.sourceBytes||
        projected>g.limits.ProjectedBytes-g.projectedBytes{return false,nil}
    if len(g.plans)==0{g.first=now}
    g.plans=append(g.plans,b)
    g.ids[b.BatchUUID]=struct{}{}
    g.records+=b.Evidence.Count
    g.sourceBytes+=b.Bytes
    g.projectedBytes+=projected
    return true,nil
}

// A span references rows in the original projection without copying them.
type localBulkSpan struct { table *sensorsor.Columns; start,end int }
type localBulkCopyUnit struct { spans []localBulkSpan; rows,bytes int }

// Iterate units in original order. Each call receives bounded references
// spanning potentially many original batches. Caller owns execution and
// must discard the group on any failure rather than publish completion.
func localBulkCopyUnits(plans []sensorsor.BatchSQL,name string,emit func(localBulkCopyUnit)error)error{
    if emit==nil{return errors.New("C1 bulk: missing COPY consumer")}
    unit:=localBulkCopyUnit{}
    flush:=func()error{
        if unit.rows==0{return nil}
        if err:=emit(unit);err!=nil{return err}
        unit=localBulkCopyUnit{}
        return nil
    }
    for _,plan:=range plans{
        if plan.Evidence==nil{return errors.New("C1 bulk: missing evidence")}
        table:=plan.Evidence.Tables[name]
        if table==nil{continue}
        for i:=0;i<table.RowCount();i++{
            n:=localCopyRowBytes(table,i)
            if n<1||n>localCopyMaxBytes{return fmt.Errorf("C1 bulk: %s row exceeds COPY byte limit",name)}
            if unit.rows==localBulkCopyMaxRows||n>localCopyMaxBytes-unit.bytes{
                if err:=flush();err!=nil{return err}
            }
            last:=len(unit.spans)-1
            if last>=0&&unit.spans[last].table==table&&unit.spans[last].end==i{
                unit.spans[last].end++
            }else{unit.spans=append(unit.spans,localBulkSpan{table,i,i+1})}
            unit.rows++;unit.bytes+=n
        }
    }
    return flush()
}
