//go:build pathfinder_pg18_integration

package sensorc1

import (
    "context"
    "fmt"
    "os"
    "path/filepath"
    "testing"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

func TestActualPostgres18LocalBinaryCOPY(t *testing.T){
    wrapper:=requireIntegration(t)
    ctx:=context.Background()
    socket:=filepath.Join(os.Getenv("RUNNER_TEMP"),"pathfinder-pg18-socket")
    if os.Getenv("RUNNER_TEMP")==""{t.Fatal("native PostgreSQL socket not configured")}
    pgAdminIntegration(t,fmt.Sprintf("INSERT INTO pathfinder.sensor (sensor_id,sensor_key,sensor_type,display_name) VALUES ('%s','udm-test','unifi','Local native test') ON CONFLICT (sensor_key) DO NOTHING;",sensorUUID))
    w,err:=OpenLocalPGWriter(ctx,socket,"pathfinder_app",CloneWriteAuthorization)
    if err!=nil{t.Fatal(err)}
    defer w.Close(ctx)
    cfg:=testCloneConfig()
    cfg.Role="pathfinder_c1_verifier"
    cfg.PSQLBinary=wrapper
    verifier,err:=NewPGCloneExecutor(cfg,nil)
    if err!=nil{t.Fatal(err)}
    if err:=verifier.VerifyReadOnlyRole(ctx);err!=nil{t.Fatal(err)}
    for _,stream:=range []sensoringest.Stream{sensoringest.Observations,sensoringest.Conntrack,sensoringest.Identity,sensoringest.Health}{
        t.Run(string(stream),func(t *testing.T){
            original:=originalFor(stream)
            original.Input.WireBatchID="local-native-copy-"+string(stream)
            original.Input.BatchUUID=sensorsor.ID("frozen-import-batch-v1",sensorUUID,string(stream),original.Input.WireBatchID)
            prepared,err:=Prepare(original.Input);if err!=nil{t.Fatal(err)}
            plan,err:=BuildSoRBatch(prepared,original);if err!=nil{t.Fatal(err)}
            native,err:=prepare(original.Input,true);if err!=nil{t.Fatal(err)}
            nativePlan:=plan
            nativePlan.Evidence=native.Evidence
            result,err:=w.Commit(ctx,nativePlan)
            if err!=nil||result.AlreadyCommitted||result.SourceRows!=1||result.CopyCalls<1{t.Fatalf("native commit: %+v %v",result,err)}
            if err:=verifier.VerifyBCompleteAfterInspect(ctx,plan);err!=nil{t.Fatalf("legacy exact independent verifier vs binary writer: %v",err)}
            result,err=w.Commit(ctx,nativePlan)
            if err!=nil||!result.AlreadyCommitted||result.CopyCalls!=0{t.Fatalf("duplicate native replay: %+v %v",result,err)}
            conflicting:=nativePlan
            conflicting.SHA=localTestDigest([]byte("conflicting payload"))
            if _,err:=w.Commit(ctx,conflicting);err==nil{t.Fatal("conflicting source accepted")}
        })
    }
    original:=originalFor(sensoringest.Observations)
    original.Input.WireBatchID="local-native-copy-rollback"
    original.Input.BatchUUID=sensorsor.ID("frozen-import-batch-v1",sensorUUID,string(original.Input.Stream),original.Input.WireBatchID)
    prepared,err:=Prepare(original.Input);if err!=nil{t.Fatal(err)}
    plan,err:=BuildSoRBatch(prepared,original);if err!=nil{t.Fatal(err)}
    // Force a child SQL type failure after parent COPY. All rows including
    // the batch metadata and completion marker must roll back together.
    plan.Evidence.Tables["sensor_dns_record"].Rows[0][7]="invalid-ttl"
    if _,err:=w.Commit(ctx,plan);err==nil{t.Fatal("invalid DNS child committed")}
    state,err:=verifier.Inspect(ctx,plan)
    if err!=nil||state!=SQLNew{t.Fatalf("failed COPY leaked batch state: %s %v",state,err)}
}
