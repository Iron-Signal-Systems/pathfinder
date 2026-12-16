package sensorc1

// A group is scheduling metadata over existing immutable batch plans.
// Do not combine source identities or allocate a second copy of evidence.
import (
    "errors"
    "fmt"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

const (
    localBulkTargetRecords = 250000
    localBulkMaxSourceBytes = 1 << 30
    localBulkMaxProjectedBytes = 1 << 30
    localBulkMaxOriginals = 1000
    localBulkMaxAge = 5 * time.Second
    localBulkCopyMaxRows = localBulkTargetRecords
    localBulkCopyMaxBytes = 128 << 20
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
    measured []localBulkMeasured
    ids map[string]struct{}
    records,sourceBytes,projectedBytes int
    first time.Time
    serviceTime time.Duration // worker writes before returning credit ownership
}

func newLocalBulkGroup(l localBulkLimits)(*localBulkGroup,error){
    if err:=l.validate();err!=nil{return nil,err}
    return &localBulkGroup{limits:l,ids:make(map[string]struct{})},nil
}

// Compute encoded-size estimates once per admitted original. The same
// compact row-size vector drives group accounting and COPY partitioning;
// no second walk over all projected columns is necessary.
type localBulkMeasured struct{
    plan sensorsor.BatchSQL
    rows map[string][]uint32
    bytes int
    sqlNative bool // rows exclusively owned and normalized for pinned PostgreSQL OIDs
}

func measureLocalBulkPlan(b sensorsor.BatchSQL,limit int)(localBulkMeasured,error){
    return measureLocalBulkPlanMode(b,limit,false)
}

func measureLocalBulkPlanMode(b sensorsor.BatchSQL,limit int,normalize bool)(localBulkMeasured,error){
    m:=localBulkMeasured{plan:b,sqlNative:normalize&&b.Evidence!=nil&&b.Evidence.IsNative()&&!b.Evidence.IsRelational()}
    cache:=make(localValueCache)
    if b.Evidence==nil{return m,errors.New("C1 bulk: missing evidence")}
    m.rows=make(map[string][]uint32,len(b.Evidence.Tables))
    for name,table:=range b.Evidence.Tables{
        if table==nil{return m,errors.New("C1 bulk: nil projected table")}
        if m.sqlNative{if err:=checkLocalBulkNativeTable(name,table);err!=nil{return m,err}}
        sizes:=make([]uint32,table.RowCount())
        for i:=range sizes{
            n:=localCopyRowBytes(table,i)
            if n<1||n>localCopyMaxBytes||n>limit-m.bytes{return m,errors.New("C1 bulk: original exceeds projected byte bounds")}
            sizes[i]=uint32(n);m.bytes+=n
            if m.sqlNative{if err:=normalizeLocalBulkNativeRow(cache,name,table.NativeRows[i]);err!=nil{return m,err}}
        }
        m.rows[name]=sizes
    }
    return m,nil
}

func localBulkProjectedBytes(b sensorsor.BatchSQL,limit int)(int,error){
    m,err:=measureLocalBulkPlan(b,limit);return m.bytes,err
}

func(g *localBulkGroup)due(now time.Time)bool{
    return len(g.plans)>0&&(!now.Before(g.first.Add(g.limits.Age))||
        g.records>=g.limits.Records||g.sourceBytes>=g.limits.SourceBytes||
        g.projectedBytes>=g.limits.ProjectedBytes||len(g.plans)>=g.limits.Originals)
}

// false,nil means release the current group and retry the unchanged input.
func(g *localBulkGroup)tryAdd(b sensorsor.BatchSQL,now time.Time)(bool,error){
    m,err:=measureLocalBulkPlan(b,g.limits.ProjectedBytes);if err!=nil{return false,err}
    return g.tryAddMeasured(m,now)
}

func(g *localBulkGroup)tryAddMeasured(m localBulkMeasured,now time.Time)(bool,error){
    b:=m.plan
    if now.IsZero(){return false,errors.New("C1 bulk: missing admission time")}
    if err:=b.Validate();err!=nil{return false,err}
    if _,ok:=g.ids[b.BatchUUID];ok{return false,errors.New("C1 bulk: duplicate original batch identity")}
    if b.Evidence.Count>g.limits.Records||b.Bytes>g.limits.SourceBytes{return false,errors.New("C1 bulk: original exceeds group record/source byte bounds")}
    projected:=m.bytes
    if projected<1||projected>g.limits.ProjectedBytes{return false,errors.New("C1 bulk: original exceeds projected byte bounds")}
    if g.due(now)||b.Evidence.Count>g.limits.Records-g.records||
        b.Bytes>g.limits.SourceBytes-g.sourceBytes||
        projected>g.limits.ProjectedBytes-g.projectedBytes{return false,nil}
    if len(g.plans)==0{g.first=now}
    g.plans=append(g.plans,b)
    g.measured=append(g.measured,m)
    g.ids[b.BatchUUID]=struct{}{}
    g.records+=b.Evidence.Count
    g.sourceBytes+=b.Bytes
    g.projectedBytes+=projected
    return true,nil
}

// A span references rows in the original projection without copying them.
type localBulkSpan struct { table *sensorsor.Columns; start,end int; sqlNative bool }
type localBulkCopyUnit struct { spans []localBulkSpan; rows,bytes int }

// Iterate units in original order. Each call receives bounded references
// spanning potentially many original batches. Caller owns execution and
// must discard the group on any failure rather than publish completion.
func localBulkCopyUnits(plans []sensorsor.BatchSQL,name string,emit func(localBulkCopyUnit)error)error{
    measured:=make([]localBulkMeasured,0,len(plans))
    for _,p:=range plans{
        m,err:=measureLocalBulkPlan(p,localBulkMaxProjectedBytes);if err!=nil{return err}
        measured=append(measured,m)
    }
    return localBulkMeasuredCopyUnits(measured,name,emit)
}
func localBulkMeasuredCopyUnits(plans []localBulkMeasured,name string,emit func(localBulkCopyUnit)error)error{
    if emit==nil{return errors.New("C1 bulk: missing COPY consumer")}
    unit:=localBulkCopyUnit{}
    flush:=func()error{
        if unit.rows==0{return nil}
        if err:=emit(unit);err!=nil{return err}
        unit=localBulkCopyUnit{}
        return nil
    }
    for _,plan:=range plans{
        table:=plan.plan.Evidence.Tables[name]
        if table==nil{continue}
        sizes:=plan.rows[name]
        if len(sizes)!=table.RowCount(){return errors.New("C1 bulk: projected rows changed after measurement")}
        for i,size:=range sizes{
            n:=int(size)
            if n<1||n>localCopyMaxBytes{return fmt.Errorf("C1 bulk: %s row exceeds COPY byte limit",name)}
            if unit.rows==localBulkCopyMaxRows||n>localBulkCopyMaxBytes-unit.bytes{
                if err:=flush();err!=nil{return err}
            }
            last:=len(unit.spans)-1
            if last>=0&&unit.spans[last].table==table&&unit.spans[last].end==i{
                unit.spans[last].end++
            }else{unit.spans=append(unit.spans,localBulkSpan{table,i,i+1,plan.sqlNative})}
            unit.rows++;unit.bytes+=n
        }
    }
    return flush()
}
