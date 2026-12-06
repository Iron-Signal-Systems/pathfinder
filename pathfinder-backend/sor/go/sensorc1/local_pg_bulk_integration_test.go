//go:build pathfinder_pg18_integration

package sensorc1

import (
    "context"
    "fmt"
    "os"
    "path/filepath"
    "testing"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

func TestActualPostgres18BulkOriginalTransactions(t *testing.T){
    requireIntegration(t)
    if os.Getenv("RUNNER_TEMP")==""{t.Fatal("native socket not configured")}
    socket:=filepath.Join(os.Getenv("RUNNER_TEMP"),"pathfinder-pg18-socket")
    ctx,cancel:=context.WithTimeout(context.Background(),60*time.Second);defer cancel()
    sensor:=sensorsor.ID("ci-bulk-sensor",sensorUUID)
    pgAdminIntegration(t,fmt.Sprintf("INSERT INTO pathfinder.sensor (sensor_id,sensor_key,sensor_type,display_name) VALUES ('%s','udm-bulk-test','unifi','Bulk transaction test') ON CONFLICT (sensor_key) DO NOTHING;",sensor))
    writer,err:=OpenLocalPGWriter(ctx,socket,"pathfinder_app",CloneWriteAuthorization);if err!=nil{t.Fatal(err)}
    defer writer.Close(context.Background())
    verifier,err:=OpenLocalPGVerifier(ctx,socket,"pathfinder_c1_verifier");if err!=nil{t.Fatal(err)}
    defer verifier.Close(context.Background())
    plan:=func(n int)(sensorsor.BatchSQL,sensorsor.BatchSQL){
        t.Helper()
        original:=originalFor(sensoringest.Observations)
        original.Input.SensorUUID=sensor
        original.Input.WireBatchID=fmt.Sprintf("ci-bulk-%d",n)
        original.Input.BatchUUID=sensorsor.ID("ci-bulk-batch",sensor,original.Input.WireBatchID)
        original.Input.SegmentOrdinalStart=int64(n)
        original.SegmentUUID=sensorsor.ID("ci-bulk-segment",sensor)
        original.SegmentSHA256=localTestDigest([]byte("ci-bulk-segment"))
        original.SegmentRecordCount=5
        original.SegmentStoredBytes=int64(len(original.Input.Payload)*5)
        original.BatchCustodyReference=fmt.Sprintf("/readonly/bulk/batch-%d",n)
        p,err:=Prepare(original.Input);if err!=nil{t.Fatal(err)}
        legacy,err:=BuildSoRBatch(p,original);if err!=nil{t.Fatal(err)}
        p,err=prepare(original.Input,true);if err!=nil{t.Fatal(err)}
        native:=legacy;native.Evidence=p.Evidence
        return native,legacy
    }
    a,la:=plan(1);b,lb:=plan(2);c,lc:=plan(3)
    result,err:=writer.commitBulk(ctx,[]sensorsor.BatchSQL{a,b})
    if err!=nil||result.NewRecords!=2||result.NewBatches!=2||result.ReplayedBatches!=0||result.CopyCalls<1{t.Fatalf("group insert: %+v %v",result,err)}
    expectedTables:=0
    expectedRows:=int64(0)
    for _,table:=range a.Evidence.Tables{
        if table.RowCount()>0{expectedTables++;expectedRows+=int64(table.RowCount()*2)}
    }
    if result.CopyCalls!=int64(expectedTables)||result.EvidenceRows!=expectedRows{
        t.Fatalf("originals did not share COPY units: %+v tables=%d rows=%d",result,expectedTables,expectedRows)
    }
    for _,p:=range []sensorsor.BatchSQL{la,lb}{
        if err=verifier.VerifyCommitted(ctx,p,time.Millisecond,time.Second);err!=nil{t.Fatal(err)}
    }
    result,err=writer.commitBulk(ctx,[]sensorsor.BatchSQL{a,c})
    if err!=nil||result.NewBatches!=1||result.ReplayedBatches!=1||result.NewRecords!=1||result.ReplayedRecords!=1{t.Fatalf("mixed replay/new: %+v %v",result,err)}
    if err=verifier.VerifyCommitted(ctx,lc,time.Millisecond,time.Second);err!=nil{t.Fatal(err)}
    result,err=writer.commitBulk(ctx,[]sensorsor.BatchSQL{a,b,c})
    if err!=nil||result.ReplayedBatches!=3||result.NewBatches!=0||result.CopyCalls!=0{t.Fatalf("group replay: %+v %v",result,err)}
    conflicting:=a;conflicting.SHA=localTestDigest([]byte("conflicting original"))
    if _,err=writer.commitBulk(ctx,[]sensorsor.BatchSQL{conflicting});err==nil{t.Fatal("conflicting replay accepted")}
    d,_:=plan(4);e,_:=plan(5)
    e.Evidence.Tables["sensor_dns_record"].NativeRows[0][7]="invalid-ttl"
    if _,err=writer.commitBulk(ctx,[]sensorsor.BatchSQL{d,e});err==nil{t.Fatal("group with invalid child committed")}
    for _,p:=range []sensorsor.BatchSQL{d,e}{
        var state string
        if err=writer.conn.QueryRow(ctx,pgInspectQuery(p)).Scan(&state);err!=nil||SQLBatchState(state)!=SQLNew{t.Fatalf("group failure leaked metadata or completion: %s %v",state,err)}
    }
}
