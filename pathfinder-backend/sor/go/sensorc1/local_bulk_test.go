package sensorc1

import (
    "fmt"
    "testing"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

func localBulkFixturePlan(t *testing.T,stream sensoringest.Stream,n int)sensorsor.BatchSQL{
    t.Helper()
    o:=originalFor(stream)
    o.Input.WireBatchID=fmt.Sprintf("pool-%s-%d",stream,n)
    o.Input.BatchUUID=sensorsor.ID("frozen-import-batch-v1",sensorUUID,string(stream),o.Input.WireBatchID)
    p,err:=Prepare(o.Input);if err!=nil{t.Fatal(err)}
    b,err:=BuildSoRBatch(p,o);if err!=nil{t.Fatal(err)}
    return b
}

func TestLocalBulkGroupLimitsAndOriginalIdentity(t *testing.T){
    a:=localBulkFixturePlan(t,sensoringest.Health,1)
    b:=localBulkFixturePlan(t,sensoringest.Health,2)
    now:=time.Now()
    base:=defaultLocalBulkLimits()
    if base.Records!=250000{t.Fatal("incorrect default target")}
    for _,kind:=range []string{"records","source bytes","projected bytes","originals","age"}{
        t.Run(kind,func(t *testing.T){
            l:=base
            projected,err:=localBulkProjectedBytes(a,l.ProjectedBytes);if err!=nil{t.Fatal(err)}
            switch kind{
            case "records":l.Records=a.Evidence.Count
            case "source bytes":l.SourceBytes=a.Bytes
            case "projected bytes":l.ProjectedBytes=projected
            case "originals":l.Originals=1
            case "age":l.Age=time.Millisecond
            }
            g,err:=newLocalBulkGroup(l);if err!=nil{t.Fatal(err)}
            ok,err:=g.tryAdd(a,now);if err!=nil||!ok{t.Fatalf("first original: %v %v",ok,err)}
            if g.records!=1||g.sourceBytes!=a.Bytes||g.projectedBytes!=projected||g.plans[0].BatchUUID!=a.BatchUUID{t.Fatal("identity or accounting mismatch")}
            if _,err:=g.tryAdd(a,now);err==nil{t.Fatal("duplicate original accepted")}
            if !g.due(now.Add(l.Age)){t.Fatal("age release not detected")}
            ok,err=g.tryAdd(b,now.Add(l.Age));if err!=nil||ok{t.Fatalf("full/aged group must release: %v %v",ok,err)}
        })
    }
    g,err:=newLocalBulkGroup(base);if err!=nil{t.Fatal(err)}
    for _,p:=range []sensorsor.BatchSQL{a,b}{
        if ok,err:=g.tryAdd(p,now);err!=nil||!ok{t.Fatalf("admission: %v %v",ok,err)}
    }
    units:=0
    err=localBulkCopyUnits(g.plans,"sensor_health",func(u localBulkCopyUnit)error{
        units++
        if u.rows!=2||len(u.spans)!=2||u.bytes>localBulkCopyMaxBytes||
            u.spans[0].table!=a.Evidence.Tables["sensor_health"]||
            u.spans[1].table!=b.Evidence.Tables["sensor_health"]{t.Fatalf("incorrect original spans: %+v",u)}
        return nil
    })
    if err!=nil||units!=1{t.Fatalf("COPY grouping: %d %v",units,err)}
}

func TestLocalBulkCopyUnitsBoundedAcrossOriginals(t *testing.T){
    a:=localBulkFixturePlan(t,sensoringest.Health,1)
    table:=a.Evidence.Tables["sensor_health"]
    // Synthetic projection tests planning only, not original batch validity.
    row:=table.Rows[0]
    table.Rows=make([][]string,localBulkCopyMaxRows+1)
    for i:=range table.Rows{table.Rows[i]=row}
    total,units:=0,0
    err:=localBulkCopyUnits([]sensorsor.BatchSQL{a},"sensor_health",func(u localBulkCopyUnit)error{
        if u.rows<1||u.rows>localBulkCopyMaxRows||u.bytes>localBulkCopyMaxBytes{t.Fatalf("COPY unit exceeds bounds: %+v",u)}
        total+=u.rows;units++;return nil
    })
    if err!=nil||total!=len(table.Rows)||units<2{t.Fatalf("COPY partition: %d %d %v",total,units,err)}
}
