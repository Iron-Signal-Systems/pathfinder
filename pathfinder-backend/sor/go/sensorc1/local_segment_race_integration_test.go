//go:build pathfinder_pg18_integration

package sensorc1

import (
    "context"
    "fmt"
    "os"
    "path/filepath"
    "strings"
    "testing"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

func TestActualPostgres18ConcurrentSegmentRegistration(t *testing.T){
    requireIntegration(t)
    if os.Getenv("RUNNER_TEMP")==""{t.Fatal("native socket not configured")}
    socket:=filepath.Join(os.Getenv("RUNNER_TEMP"),"pathfinder-pg18-socket")
    sensor:=sensorsor.ID("ci-segment-race-sensor",sensorUUID)
    pgAdminIntegration(t,fmt.Sprintf("INSERT INTO pathfinder.sensor (sensor_id,sensor_key,sensor_type,display_name) VALUES ('%s','udm-segment-race','unifi','Concurrent segment registration test') ON CONFLICT (sensor_key) DO NOTHING;",sensor))
    for _,tc:=range []struct{name string; conflict bool; change func(*sensorsor.BatchSQL)}{
        {"identical",false,func(*sensorsor.BatchSQL){}},
        {"primary_key_conflict",true,func(b *sensorsor.BatchSQL){b.SegmentSHA=localTestDigest([]byte("different source bytes"))}},
        {"natural_key_conflict",true,func(b *sensorsor.BatchSQL){b.SegmentUUID=sensorsor.ID("other-segment",b.SegmentUUID)}},
        {"metadata_conflict",true,func(b *sensorsor.BatchSQL){b.SegmentReference+="-conflicting"}},
    }{
        t.Run(tc.name,func(t *testing.T){
            ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second)
            defer cancel()
            original:=originalFor(sensoringest.Health)
            original.Input.SensorUUID=sensor
            original.Input.WireBatchID="ci-segment-race-"+tc.name
            original.Input.BatchUUID=sensorsor.ID("ci-segment-race-batch",sensor,tc.name)
            original.SegmentSHA256=localTestDigest([]byte("ci-segment-race-"+tc.name))
            original.SegmentUUID=sensorsor.ID("ci-segment-race-segment",sensor,tc.name)
            original.SegmentReference="/readonly/frozen/ci-segment-race-"+tc.name
            prepared,err:=Prepare(original.Input);if err!=nil{t.Fatal(err)}
            legacy,err:=BuildSoRBatch(prepared,original);if err!=nil{t.Fatal(err)}
            native,err:=prepare(original.Input,true);if err!=nil{t.Fatal(err)}
            plan:=legacy
            plan.Evidence=native.Evidence
            blocker,err:=OpenLocalPGWriter(ctx,socket,"pathfinder_app",CloneWriteAuthorization);if err!=nil{t.Fatal(err)}
            defer blocker.Close(context.Background())
            worker,err:=OpenLocalPGWriter(ctx,socket,"pathfinder_app",CloneWriteAuthorization);if err!=nil{t.Fatal(err)}
            defer worker.Close(context.Background())
            tx,err:=blocker.conn.Begin(ctx);if err!=nil{t.Fatal(err)}
            defer tx.Rollback(context.Background())
            registered:=plan
            tc.change(&registered)
            // The winning transaction is deliberately uncommitted when
            // the worker inspects. It must contend at INSERT, not simply
            // discover an already-visible registration.
            if _,err=tx.Exec(ctx,`INSERT INTO pathfinder.sensor_segment
                (segment_id,sensor_id,stream,source_filename,stored_sha256,stored_bytes,record_count,custody_reference)
                VALUES ($1::text::uuid,$2::text::uuid,$3,$4,$5,$6,$7,$8)`,
                registered.SegmentUUID,registered.SensorUUID,registered.Stream,registered.SegmentFilename,
                registered.SegmentSHA,registered.SegmentBytes,registered.SegmentRecords,registered.SegmentReference);err!=nil{t.Fatal(err)}
            type outcome struct{ result LocalCommitResult; err error }
            done:=make(chan outcome,1)
            go func(){r,e:=worker.Commit(ctx,plan);done<-outcome{r,e}}()
            // Always release the blocker and join the worker, even on
            // test failure; do not close a pgx connection while in use.
            joined:=false
            defer func(){
                cancel()
                _=tx.Rollback(context.Background())
                if !joined{<-done}
            }()
            deadline:=time.NewTimer(8*time.Second);defer deadline.Stop()
            tick:=time.NewTicker(10*time.Millisecond);defer tick.Stop()
            waiting:=false
            for !waiting{
                select{
                case r:=<-done:joined=true;t.Fatalf("worker exited before concurrent insertion: %+v",r)
                case <-deadline.C:t.Fatal("worker did not reach conflicting segment insert")
                case <-ctx.Done():t.Fatal(ctx.Err())
                case <-tick.C:
                    if _,err=tx.Exec(ctx,"SELECT pg_stat_clear_snapshot()");err!=nil{t.Fatal(err)}
                    if err=tx.QueryRow(ctx,`SELECT EXISTS(SELECT 1 FROM pg_stat_activity
                        WHERE pid=$1 AND wait_event_type='Lock')`,int32(worker.conn.PgConn().PID())).Scan(&waiting);err!=nil{t.Fatal(err)}
                }
            }
            if err=tx.Commit(ctx);err!=nil{t.Fatal(err)}
            result:=<-done;joined=true
            if tc.conflict{
                if result.err==nil||!strings.Contains(result.err.Error(),"source segment conflict"){t.Fatalf("expected fail-closed metadata conflict: %+v",result)}
                var count int
                if err=blocker.conn.QueryRow(ctx,"SELECT count(*) FROM pathfinder.sensor_batch WHERE batch_id=$1::text::uuid",plan.BatchUUID).Scan(&count);err!=nil||count!=0{t.Fatalf("conflict leaked batch: %d %v",count,err)}
                return
            }
            if result.err!=nil||result.result.AlreadyCommitted||result.result.SourceRows!=1{t.Fatalf("identical concurrent registration failed: %+v",result)}
            verifier,err:=OpenLocalPGVerifier(ctx,socket,"pathfinder_c1_verifier");if err!=nil{t.Fatal(err)}
            defer verifier.Close(context.Background())
            if err=verifier.VerifyCommitted(ctx,legacy,time.Millisecond,time.Second);err!=nil{t.Fatalf("independent readback: %v",err)}
            replay,err:=worker.Commit(ctx,plan)
            if err!=nil||!replay.AlreadyCommitted||replay.CopyCalls!=0{t.Fatalf("duplicate replay: %+v %v",replay,err)}
        })
    }
}
