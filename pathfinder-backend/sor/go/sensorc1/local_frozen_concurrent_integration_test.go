//go:build pathfinder_pg18_integration

package sensorc1

import (
    "context"
    "encoding/json"
    "sync"
    "fmt"
    "os"
    "path/filepath"
    "testing"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

// Exercise the actual local source -> adaptive SQL pool -> independent native
// verifier chain, not only isolated SQL components. CI shares a process for
// this integration test; the FreeBSD acceptance harness uses separate OS
// processes and SQL identities inside pathfinder-sor.
func TestActualPostgres18LocalFrozenConcurrentAcceptance(t *testing.T){
    requireIntegration(t)
    if os.Getenv("RUNNER_TEMP")==""{t.Fatal("native socket not configured")}
    socket:=filepath.Join(os.Getenv("RUNNER_TEMP"),"pathfinder-pg18-socket")
    ctx,cancel:=context.WithTimeout(context.Background(),60*time.Second);defer cancel()
    // Isolate the synthetic native sensor registration from legacy frozen fixtures.
    nativeUUID:=sensorsor.ID("ci-native-frozen-sensor",sensorUUID)
    pgAdminIntegration(t,fmt.Sprintf("INSERT INTO pathfinder.sensor (sensor_id,sensor_key,sensor_type,display_name) VALUES ('%s','udm-native-test','unifi','Local native test') ON CONFLICT (sensor_key) DO NOTHING;",nativeUUID))
    root:=t.TempDir()
    roster:=LocalFrozenRoster{SensorID:sensorID,SensorUUID:nativeUUID}
    summary:=FrozenSummary{StoredSHA256:map[string]string{}}
    for _,stream:=range []sensoringest.Stream{sensoringest.Observations,sensoringest.Conntrack,sensoringest.Identity,sensoringest.Health}{
        fixture,r:=localRosterFixture(t,stream,true)
        segment:=r.Segments[0]
        for i:=range segment.Batches{
            b:=&segment.Batches[i]
            b.UUID=sensorsor.ID("frozen-import-batch-v1",nativeUUID,string(stream),b.WireID)
        }
        raw,err:=os.ReadFile(filepath.Join(fixture,segment.RelativePath));if err!=nil{t.Fatal(err)}
        path:=filepath.Join(root,segment.RelativePath)
        if err=os.MkdirAll(filepath.Dir(path),0700);err!=nil{t.Fatal(err)}
        if err=os.WriteFile(path,raw,0600);err!=nil{t.Fatal(err)}
        roster.Segments=append(roster.Segments,segment)
        roster.Files+=r.Files;roster.Batches+=r.Batches;roster.Records+=r.Records
        summary.StoredSHA256[segment.RelativePath]=segment.SHA256
    }
    var err error
    roster.ManifestSHA256,err=FrozenArchiveFingerprint(summary);if err!=nil{t.Fatal(err)}
    type bOutcome struct{result LocalBResult;err error}
    done:=make(chan bOutcome,1)
    go func(){
        result,err:=RunLocalFrozenB(ctx,root,roster,roster.ManifestSHA256,socket,"pathfinder_c1_verifier",
            LocalBOptions{ReaderWorkers:4,SQLWorkers:4,Poll:10*time.Millisecond,MaxWait:30*time.Second},nil)
        done<-bOutcome{result,err}
    }()
    // B is launched independently before the writer and cannot claim
    // verification merely because the pinned source exists.
    select{
    case early:=<-done:t.Fatalf("B completed before writer: %+v",early)
    case <-time.After(100*time.Millisecond):
    }
    result,metrics,err:=RunLocalFrozenWriter(ctx,root,roster,roster.ManifestSHA256,socket,"pathfinder_app",
        CloneWriteAuthorization,4,LocalPoolOptions{MinWorkers:4,MaxWorkers:8,QueuePerFamily:2})
    if err!=nil{cancel();<-done;t.Fatal(err)}
    if result.Records!=4||result.Batches!=4||result.Files!=4{t.Fatalf("writer source reconciliation: %+v",result)}
    for _,stream:=range localFamilyNames{
        m:=metrics.Families[stream]
        if m.CommittedRecords!=1||m.ReplayedRecords!=0||m.CopyCalls<1{t.Fatalf("writer family %s: %+v",stream,m)}
    }
    verified:=<-done
    if verified.err!=nil||verified.result.VerifiedRecords!=4||verified.result.VerifiedBatches!=4||verified.result.Source.Files!=4{
        t.Fatalf("independent concurrent B: %+v error=%v",verified.result,verified.err)
    }
    // A second writer pass must be entirely replay, never new throughput.
    _,metrics,err=RunLocalFrozenWriter(ctx,root,roster,roster.ManifestSHA256,socket,"pathfinder_app",
        CloneWriteAuthorization,4,LocalPoolOptions{MinWorkers:4,MaxWorkers:8,QueuePerFamily:2})
    if err!=nil{t.Fatal(err)}
    for _,stream:=range localFamilyNames{
        m:=metrics.Families[stream]
        if m.CommittedRecords!=0||m.ReplayedRecords!=1||m.CopyCalls!=0{t.Fatalf("duplicate replay family %s: %+v",stream,m)}
    }
}

func TestActualPostgres18LocalFrozenBulkConcurrentAcceptance(t *testing.T){
    requireIntegration(t)
    if os.Getenv("RUNNER_TEMP")==""{t.Fatal("native socket not configured")}
    socket:=filepath.Join(os.Getenv("RUNNER_TEMP"),"pathfinder-pg18-socket")
    ctx,cancel:=context.WithTimeout(context.Background(),60*time.Second);defer cancel()
    // Isolate the synthetic native sensor registration from legacy frozen fixtures.
    nativeUUID:=sensorsor.ID("ci-native-bulk-frozen-sensor",sensorUUID)
    pgAdminIntegration(t,fmt.Sprintf("INSERT INTO pathfinder.sensor (sensor_id,sensor_key,sensor_type,display_name) VALUES ('%s','udm-native-bulk-test','unifi','Local native bulk test') ON CONFLICT (sensor_key) DO NOTHING;",nativeUUID))
    root:=t.TempDir()
    roster:=LocalFrozenRoster{SensorID:sensorID,SensorUUID:nativeUUID}
    summary:=FrozenSummary{StoredSHA256:map[string]string{}}
    for _,stream:=range []sensoringest.Stream{sensoringest.Observations,sensoringest.Conntrack,sensoringest.Identity,sensoringest.Health}{
        fixture,r:=localRosterFixture(t,stream,true)
        segment:=r.Segments[0]
        for i:=range segment.Batches{
            b:=&segment.Batches[i]
            b.UUID=sensorsor.ID("frozen-import-batch-v1",nativeUUID,string(stream),b.WireID)
        }
        raw,err:=os.ReadFile(filepath.Join(fixture,segment.RelativePath));if err!=nil{t.Fatal(err)}
        path:=filepath.Join(root,segment.RelativePath)
        if err=os.MkdirAll(filepath.Dir(path),0700);err!=nil{t.Fatal(err)}
        if err=os.WriteFile(path,raw,0600);err!=nil{t.Fatal(err)}
        roster.Segments=append(roster.Segments,segment)
        roster.Files+=r.Files;roster.Batches+=r.Batches;roster.Records+=r.Records
        summary.StoredSHA256[segment.RelativePath]=segment.SHA256
    }
    var err error
    roster.ManifestSHA256,err=FrozenArchiveFingerprint(summary);if err!=nil{t.Fatal(err)}
    type bOutcome struct{result LocalBResult;err error}
    done:=make(chan bOutcome,1)
    go func(){
        result,err:=RunLocalFrozenB(ctx,root,roster,roster.ManifestSHA256,socket,"pathfinder_c1_verifier",
            LocalBOptions{ReaderWorkers:4,SQLWorkers:4,Poll:10*time.Millisecond,MaxWait:30*time.Second},nil)
        done<-bOutcome{result,err}
    }()
    // B is launched independently before the writer and cannot claim
    // verification merely because the pinned source exists.
    select{
    case early:=<-done:t.Fatalf("B completed before writer: %+v",early)
    case <-time.After(100*time.Millisecond):
    }
    result,metrics,err:=RunLocalFrozenWriter(ctx,root,roster,roster.ManifestSHA256,socket,"pathfinder_app",
        CloneWriteAuthorization,4,LocalPoolOptions{MinWorkers:4,MaxWorkers:8,QueuePerFamily:2,BulkGroupRecords:250000})
    if err!=nil{cancel();<-done;t.Fatal(err)}
    if result.Records!=4||result.Batches!=4||result.Files!=4{t.Fatalf("writer source reconciliation: %+v",result)}
    for _,stream:=range localFamilyNames{
        m:=metrics.Families[stream]
        if m.CommittedRecords!=1||m.ReplayedRecords!=0||m.CopyCalls<1||m.BulkGroups!=1||m.BulkSQLUnits!=1{t.Fatalf("writer family %s: %+v",stream,m)}
    }
    verified:=<-done
    if verified.err!=nil||verified.result.VerifiedRecords!=4||verified.result.VerifiedBatches!=4||verified.result.Source.Files!=4{
        t.Fatalf("independent concurrent B: %+v error=%v",verified.result,verified.err)
    }
    // A second writer pass must be entirely replay, never new throughput.
    _,metrics,err=RunLocalFrozenWriter(ctx,root,roster,roster.ManifestSHA256,socket,"pathfinder_app",
        CloneWriteAuthorization,4,LocalPoolOptions{MinWorkers:4,MaxWorkers:8,QueuePerFamily:2,BulkGroupRecords:250000})
    if err!=nil{t.Fatal(err)}
    for _,stream:=range localFamilyNames{
        m:=metrics.Families[stream]
        if m.CommittedRecords!=0||m.ReplayedRecords!=1||m.CopyCalls!=0{t.Fatalf("duplicate replay family %s: %+v",stream,m)}
    }
}

func TestActualPostgres18LocalCommitReadyB(t *testing.T){
    requireIntegration(t)
    if os.Getenv("RUNNER_TEMP")==""{t.Fatal("native socket not configured")}
    socket:=filepath.Join(os.Getenv("RUNNER_TEMP"),"pathfinder-pg18-socket")
    ctx,cancel:=context.WithTimeout(context.Background(),60*time.Second);defer cancel()
    // Isolate the synthetic native sensor registration from legacy frozen fixtures.
    nativeUUID:=sensorsor.ID("ci-ready-bulk-frozen-sensor",sensorUUID)
    pgAdminIntegration(t,fmt.Sprintf("INSERT INTO pathfinder.sensor (sensor_id,sensor_key,sensor_type,display_name) VALUES ('%s','udm-ready-bulk-test','unifi','Local ready bulk test') ON CONFLICT (sensor_key) DO NOTHING;",nativeUUID))
    root:=t.TempDir()
    roster:=LocalFrozenRoster{SensorID:sensorID,SensorUUID:nativeUUID}
    summary:=FrozenSummary{StoredSHA256:map[string]string{}}
    for _,stream:=range []sensoringest.Stream{sensoringest.Observations,sensoringest.Conntrack,sensoringest.Identity,sensoringest.Health}{
        fixture,r:=localRosterFixture(t,stream,true)
        segment:=r.Segments[0]
        for i:=range segment.Batches{
            b:=&segment.Batches[i]
            b.UUID=sensorsor.ID("frozen-import-batch-v1",nativeUUID,string(stream),b.WireID)
        }
        raw,err:=os.ReadFile(filepath.Join(fixture,segment.RelativePath));if err!=nil{t.Fatal(err)}
        path:=filepath.Join(root,segment.RelativePath)
        if err=os.MkdirAll(filepath.Dir(path),0700);err!=nil{t.Fatal(err)}
        if err=os.WriteFile(path,raw,0600);err!=nil{t.Fatal(err)}
        roster.Segments=append(roster.Segments,segment)
        roster.Files+=r.Files;roster.Batches+=r.Batches;roster.Records+=r.Records
        summary.StoredSHA256[segment.RelativePath]=segment.SHA256
    }
    var err error
    roster.ManifestSHA256,err=FrozenArchiveFingerprint(summary);if err!=nil{t.Fatal(err)}
    type outcome struct{result LocalBResult;err error}
    done:=make(chan outcome,1)
    go func(){
        result,err:=RunLocalCommitReadyB(ctx,root,roster,roster.ManifestSHA256,socket,"pathfinder_c1_verifier",30*time.Second,nil)
        done<-outcome{result,err}
    }()
    select{
    case early:=<-done:t.Fatalf("B accepted before SQL commit: %+v",early)
    case <-time.After(100*time.Millisecond):
    }
    _,metrics,err:=RunLocalFrozenWriter(ctx,root,roster,roster.ManifestSHA256,socket,"pathfinder_app",
        CloneWriteAuthorization,4,LocalPoolOptions{MinWorkers:4,MaxWorkers:8,QueuePerFamily:2,BulkGroupRecords:250000})
    if err!=nil{cancel();<-done;t.Fatal(err)}
    got:=<-done
    if got.err!=nil||got.result.VerifiedRecords!=4||got.result.VerifiedBatches!=4||got.result.Source.Files!=4{
        t.Fatalf("commit-ready B: %+v error=%v writer=%+v",got.result,got.err,metrics)
    }
    if got.result.Source.LocalReaderWorkers!=0||got.result.Source.LocalPreparationWorkers!=0||got.result.PeakWorkers<1||got.result.PeakWorkers>32{
        t.Fatalf("relational proof unexpectedly ran source projection: %+v",got.result)
    }
    // Restart must discover durable committed originals even if NOTIFY
    // occurred before LISTEN. No writer-supplied proof or replay required.
    var planMu sync.Mutex
    plans:=map[string]int{}
    again,err:=RunLocalCommitReadyBAdaptive(ctx,root,roster,roster.ManifestSHA256,socket,"pathfinder_c1_verifier",LocalReadyBOptions{MinSQLWorkers:1,MaxSQLWorkers:32,MaxWait:5*time.Second,Explain:func(table string,n int,plan string){planMu.Lock();defer planMu.Unlock();if n>0&&json.Valid([]byte(plan)){plans[table]++}}},nil)
    if err!=nil||again.VerifiedRecords!=4{t.Fatalf("durable ledger recovery: %+v %v",again,err)}
    if len(plans)!=4{t.Fatalf("expected four valid independent coverage plans: %v",plans)}
    for table,n:=range plans{if n!=1{t.Fatalf("duplicate EXPLAIN for %s: %d",table,n)}}
    // A matching count in the completion ledger is insufficient if the
    // committed parent ordinal is wrong.
    pgAdminIntegration(t,fmt.Sprintf("UPDATE pathfinder.sensor_health SET segment_record_ordinal=segment_record_ordinal+1 WHERE sensor_id='%s';",nativeUUID))
    if _,err=RunLocalCommitReadyB(ctx,root,roster,roster.ManifestSHA256,socket,"pathfinder_c1_verifier",time.Second,nil);err==nil{
        t.Fatal("B accepted wrong parent ordinal")
    }
    pgAdminIntegration(t,fmt.Sprintf("UPDATE pathfinder.sensor_health SET segment_record_ordinal=segment_record_ordinal-1 WHERE sensor_id='%s';",nativeUUID))
    // Cross-partition timestamp/ordinal duplication is possible under
    // PostgreSQL's time-leading unique constraints. A time-pruned proof
    // would hide this extra original ordinal outside the ledger window.
    pgAdminIntegration(t,fmt.Sprintf(`INSERT INTO pathfinder.sensor_conntrack_event
        SELECT (jsonb_populate_record(NULL::pathfinder.sensor_conntrack_event,
            to_jsonb(d)||jsonb_build_object('observed_at','2099-01-01T00:00:00Z'))).*
        FROM pathfinder.sensor_conntrack_event d WHERE d.sensor_id='%s' LIMIT 1;`,nativeUUID))
    if _,err=RunLocalCommitReadyB(ctx,root,roster,roster.ManifestSHA256,socket,"pathfinder_c1_verifier",time.Second,nil);err==nil{
        t.Fatal("B hid extra record in another partition")
    }
    pgAdminIntegration(t,fmt.Sprintf("DELETE FROM pathfinder.sensor_conntrack_event WHERE sensor_id='%s' AND observed_at='2099-01-01T00:00:00Z';",nativeUUID))
    if _,err=RunLocalCommitReadyB(ctx,root,roster,roster.ManifestSHA256,socket,"pathfinder_c1_verifier",5*time.Second,nil);err!=nil{t.Fatalf("restored cross-partition proof: %v",err)}
    // Missing DNS child must fail despite exact parent/completion counts.
    pgAdminIntegration(t,fmt.Sprintf("DELETE FROM pathfinder.sensor_dns_question d USING pathfinder.sensor_observation o WHERE d.observation_id=o.observation_id AND d.observation_at=o.observed_at AND o.sensor_id='%s';",nativeUUID))
    if _,err=RunLocalCommitReadyB(ctx,root,roster,roster.ManifestSHA256,socket,"pathfinder_c1_verifier",time.Second,nil);err==nil{
        t.Fatal("B accepted missing DNS child")
    }
}

func TestActualPostgres18ReceiverReadyConcurrent(t *testing.T){
    requireIntegration(t)
    if os.Getenv("RUNNER_TEMP")==""{t.Fatal("native socket not configured")}
    socket:=filepath.Join(os.Getenv("RUNNER_TEMP"),"pathfinder-pg18-socket")
    ctx,cancel:=context.WithTimeout(context.Background(),60*time.Second);defer cancel()
    // Isolate the synthetic native sensor registration from legacy frozen fixtures.
    nativeUUID:=sensorsor.ID("ci-receiver-ready-sensor",sensorUUID)
    pgAdminIntegration(t,fmt.Sprintf("INSERT INTO pathfinder.sensor (sensor_id,sensor_key,sensor_type,display_name) VALUES ('%s','udm-receiver-ready-test','unifi','Receiver READY test') ON CONFLICT (sensor_key) DO NOTHING;",nativeUUID))
    root:=t.TempDir()
    roster:=LocalFrozenRoster{SensorID:sensorID,SensorUUID:nativeUUID}
    summary:=FrozenSummary{StoredSHA256:map[string]string{}}
    for _,stream:=range []sensoringest.Stream{sensoringest.Observations,sensoringest.Conntrack,sensoringest.Identity,sensoringest.Health}{
        fixture,r:=localRosterFixture(t,stream,true)
        segment:=r.Segments[0]
        for i:=range segment.Batches{
            b:=&segment.Batches[i]
            b.UUID=sensorsor.ID("frozen-import-batch-v1",nativeUUID,string(stream),b.WireID)
        }
        raw,err:=os.ReadFile(filepath.Join(fixture,segment.RelativePath));if err!=nil{t.Fatal(err)}
        path:=filepath.Join(root,segment.RelativePath)
        if err=os.MkdirAll(filepath.Dir(path),0700);err!=nil{t.Fatal(err)}
        if err=os.WriteFile(path,raw,0600);err!=nil{t.Fatal(err)}
        roster.Segments=append(roster.Segments,segment)
        roster.Files+=r.Files;roster.Batches+=r.Batches;roster.Records+=r.Records
        summary.StoredSHA256[segment.RelativePath]=segment.SHA256
    }
    var err error
    roster.ManifestSHA256,err=FrozenArchiveFingerprint(summary);if err!=nil{t.Fatal(err)}
    ready:=filepath.Join(t.TempDir(),"receiver-ready")
    if err=os.Mkdir(ready,0750);err!=nil{t.Fatal(err)}
    if err=os.Chmod(ready,0750);err!=nil{t.Fatal(err)}
    store,err:=sensoringest.OpenReadyCustody(ready);if err!=nil{t.Fatal(err)}
    type outcome struct{result LocalBResult;err error}
    bDone:=make(chan outcome,1)
    aDone:=make(chan error,1)
    go func(){
        result,e:=RunLocalCommitReadyBAdaptive(ctx,"",roster,roster.ManifestSHA256,socket,"pathfinder_c1_verifier",LocalReadyBOptions{MinSQLWorkers:1,MaxSQLWorkers:32,MaxWait:30*time.Second,ReceiverReadyDir:ready},nil)
        bDone<-outcome{result,e}
    }()
    go func(){
        result,metrics,e:=RunLocalReceiverWriter(ctx,ready,roster,roster.ManifestSHA256,socket,"pathfinder_app",CloneWriteAuthorization,30*time.Second,LocalPoolOptions{MinWorkers:1,MaxWorkers:8,QueuePerFamily:2,PreparationWorkers:8,BulkGroupRecords:250000})
        if e==nil&&(result.Records!=4||result.LocalReaderWorkers!=0){e=fmt.Errorf("writer READY source mismatch: %+v %+v",result,metrics)}
        aDone<-e
    }()
    select{case e:=<-aDone:t.Fatalf("A exited before receiver READY: %v",e);case b:=<-bDone:t.Fatalf("B exited before receiver READY: %+v",b);case <-time.After(100*time.Millisecond):}
    receiver,err:=ReplayFrozenToReceiver(ctx,root,roster,roster.ManifestSHA256,store,4,nil)
    if err!=nil{cancel();<-aDone;<-bDone;t.Fatal(err)}
    if receiver.Records!=4||receiver.Batches!=4{t.Fatalf("receiver totals: %+v",receiver)}
    if err=<-aDone;err!=nil{cancel();<-bDone;t.Fatal(err)}
    verified:=<-bDone
    if verified.err!=nil||verified.result.VerifiedRecords!=4||verified.result.Source.LocalReaderWorkers!=0||verified.result.Source.LocalPreparationWorkers!=0{t.Fatalf("B READY proof: %+v",verified)}
    // Remove the compressed archive: both consumers must recover using
    // only receiver-published custody. B reads no NDJSON payload.
    if err=os.RemoveAll(root);err!=nil{t.Fatal(err)}
    // Loss of the advisory hint index must not lose durable READY work.
    if err=os.Remove(filepath.Join(ready,sensoringest.ReadyHintFilename));err!=nil{t.Fatal(err)}
    _,metrics,err:=RunLocalReceiverWriter(ctx,ready,roster,roster.ManifestSHA256,socket,"pathfinder_app",CloneWriteAuthorization,5*time.Second,LocalPoolOptions{MinWorkers:1,MaxWorkers:8,QueuePerFamily:2,PreparationWorkers:8,BulkGroupRecords:250000})
    if err!=nil{t.Fatal(err)}
    for _,f:=range metrics.Families{if f.CommittedRecords!=0||f.ReplayedRecords!=1{t.Fatalf("READY replay: %+v",f)}}
    pgAdminIntegration(t,fmt.Sprintf("UPDATE pathfinder.sensor_batch SET preserved_at=preserved_at+interval '1 second' WHERE sensor_id='%s';",nativeUUID))
    if _,err=RunLocalCommitReadyBAdaptive(ctx,"",roster,roster.ManifestSHA256,socket,"pathfinder_c1_verifier",LocalReadyBOptions{MinSQLWorkers:1,MaxSQLWorkers:32,MaxWait:5*time.Second,ReceiverReadyDir:ready},nil);err==nil{t.Fatal("B accepted receiver timestamp tamper")}
}
