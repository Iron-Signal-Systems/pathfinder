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

func TestActualPostgres18LocalConcurrentPool(t *testing.T){
    wrapper:=requireIntegration(t)
    if os.Getenv("RUNNER_TEMP")==""{t.Fatal("native PostgreSQL socket not configured")}
    socket:=filepath.Join(os.Getenv("RUNNER_TEMP"),"pathfinder-pg18-socket")
    ctx,cancel:=context.WithTimeout(context.Background(),90*time.Second)
    defer cancel()
    pgAdminIntegration(t,fmt.Sprintf("INSERT INTO pathfinder.sensor (sensor_id,sensor_key,sensor_type,display_name) VALUES ('%s','udm-test','unifi','Local native test') ON CONFLICT (sensor_key) DO NOTHING;",sensorUUID))
    var plans []sensorsor.BatchSQL
    for n:=0;n<4;n++{
        for _,stream:=range []sensoringest.Stream{sensoringest.Observations,sensoringest.Conntrack,sensoringest.Identity,sensoringest.Health}{
            plans=append(plans,localPoolPlan(t,stream,n))
        }
    }
    factory:=func(c context.Context)(LocalCommitWorker,error){return OpenLocalPGWriter(c,socket,"pathfinder_app",CloneWriteAuthorization)}
    source:=func(c context.Context,emit func(sensorsor.BatchSQL)error)error{
        for _,b:=range plans{if err:=emit(b);err!=nil{return err}}
        return nil
    }
    opts:=LocalPoolOptions{MinWorkers:4,MaxWorkers:8,QueuePerFamily:2}
    m,err:=RunLocalPool(ctx,opts,factory,source)
    if err!=nil{t.Fatal(err)}
    if m.WorkersOpened<4||m.PeakWorkers>8{t.Fatalf("native worker bounds: %+v",m)}
    for _,name:=range localFamilyNames{
        if m.Families[name].CommittedRecords!=4{t.Fatalf("incomplete native commit: %s %+v",name,m)}
    }
    cfg:=testCloneConfig();cfg.Role="pathfinder_c1_verifier";cfg.PSQLBinary=wrapper
    verifier,err:=NewPGCloneExecutor(cfg,nil);if err!=nil{t.Fatal(err)}
    if err=verifier.VerifyReadOnlyRole(ctx);err!=nil{t.Fatal(err)}
    for _,b:=range plans{
        if err=verifier.VerifyBCompleteAfterInspect(ctx,b);err!=nil{t.Fatalf("native concurrent SQL readback %s: %v",b.BatchUUID,err)}
    }
    // Repeated replay must reuse the exact original batch ledger and never
    // inflate newly committed source records or emit duplicate COPY.
    m,err=RunLocalPool(ctx,opts,factory,source)
    if err!=nil{t.Fatal(err)}
    for _,name:=range localFamilyNames{
        f:=m.Families[name]
        if f.ReplayedRecords!=4||f.CommittedRecords!=0||f.CopyCalls!=0{t.Fatalf("native replay %s: %+v",name,f)}
    }
}
