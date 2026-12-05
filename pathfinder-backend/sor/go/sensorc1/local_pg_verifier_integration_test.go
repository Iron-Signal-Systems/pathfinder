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

func TestActualPostgres18NativeLocalVerifier(t *testing.T){
    requireIntegration(t)
    if os.Getenv("RUNNER_TEMP")==""{t.Fatal("native socket not configured")}
    socket:=filepath.Join(os.Getenv("RUNNER_TEMP"),"pathfinder-pg18-socket")
    ctx,cancel:=context.WithTimeout(context.Background(),60*time.Second);defer cancel()
    pgAdminIntegration(t,fmt.Sprintf("INSERT INTO pathfinder.sensor (sensor_id,sensor_key,sensor_type,display_name) VALUES ('%s','udm-test','unifi','Local native test') ON CONFLICT (sensor_key) DO NOTHING;",sensorUUID))
    writer,err:=OpenLocalPGWriter(ctx,socket,"pathfinder_app",CloneWriteAuthorization)
    if err!=nil{t.Fatal(err)}
    defer writer.Close(ctx)
    b,err:=OpenLocalPGVerifier(ctx,socket,"pathfinder_c1_verifier")
    if err!=nil{t.Fatal(err)}
    defer b.Close(ctx)
    if unsafe,err:=OpenLocalPGVerifier(ctx,socket,"pathfinder_app");err==nil{
        unsafe.Close(ctx);t.Fatal("writer role accepted as read-only verifier")
    }
    var observation sensorsor.BatchSQL
    for _,stream:=range []sensoringest.Stream{sensoringest.Observations,sensoringest.Conntrack,sensoringest.Identity,sensoringest.Health}{
        t.Run(string(stream),func(t *testing.T){
            original:=originalFor(stream)
            original.Input.WireBatchID="local-native-b-"+string(stream)
            original.Input.BatchUUID=sensorsor.ID("frozen-import-batch-v1",sensorUUID,string(stream),original.Input.WireBatchID)
            p,err:=Prepare(original.Input);if err!=nil{t.Fatal(err)}
            plan,err:=BuildSoRBatch(p,original);if err!=nil{t.Fatal(err)}
            if _,err=writer.Commit(ctx,plan);err!=nil{t.Fatal(err)}
            if err=b.VerifyCommitted(ctx,plan,time.Millisecond,time.Second);err!=nil{t.Fatal(err)}
            if stream==sensoringest.Observations{observation=plan}
        })
    }
    if err=b.VerifyFinalCatalog(ctx);err!=nil{t.Fatal(err)}
    // Raw JSON evidence is verified separately from its typed columns.
    // Keep typed columns unchanged while introducing an extra JSON key.
    pgAdminIntegration(t,fmt.Sprintf(`UPDATE pathfinder.sensor_observation SET raw_record=raw_record || '{"ci_tampered":true}'::jsonb WHERE batch_id='%s'::uuid;`,observation.BatchUUID))
    if err=b.VerifyCommitted(ctx,observation,time.Millisecond,time.Second);err==nil{t.Fatal("raw JSONB tamper not detected")}
    pgAdminIntegration(t,fmt.Sprintf("UPDATE pathfinder.sensor_observation SET raw_record=raw_record-'ci_tampered' WHERE batch_id='%s'::uuid;",observation.BatchUUID))
    if err=b.VerifyCommitted(ctx,observation,time.Millisecond,time.Second);err!=nil{t.Fatal(err)}

    pgAdminIntegration(t,fmt.Sprintf("UPDATE pathfinder.sensor_observation SET tls_sni='tampered.invalid' WHERE batch_id='%s'::uuid;",observation.BatchUUID))
    if err=b.VerifyCommitted(ctx,observation,time.Millisecond,time.Second);err==nil{t.Fatal("typed parent tamper not detected")}
    pgAdminIntegration(t,fmt.Sprintf("UPDATE pathfinder.sensor_observation SET tls_sni='example.org' WHERE batch_id='%s'::uuid;",observation.BatchUUID))
    if err=b.VerifyCommitted(ctx,observation,time.Millisecond,time.Second);err!=nil{t.Fatal(err)}
    pgAdminIntegration(t,fmt.Sprintf("DELETE FROM pathfinder.sensor_dns_question WHERE observation_id IN (SELECT observation_id FROM pathfinder.sensor_observation WHERE batch_id='%s'::uuid);",observation.BatchUUID))
    if err=b.VerifyCommitted(ctx,observation,time.Millisecond,time.Second);err==nil{t.Fatal("missing DNS child not detected")}
    pgAdminIntegration(t,"GRANT UPDATE(tls_sni) ON pathfinder.sensor_observation TO pathfinder_c1_verifier;")
    defer pgAdminIntegration(t,"REVOKE UPDATE(tls_sni) ON pathfinder.sensor_observation FROM pathfinder_c1_verifier;")
    if err=b.VerifyFinalCatalog(ctx);err==nil{t.Fatal("new verifier write grant not detected")}
}
