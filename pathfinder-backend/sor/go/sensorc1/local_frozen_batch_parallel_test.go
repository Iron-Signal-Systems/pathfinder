package sensorc1

import (
    "bytes"
    "compress/gzip"
    "context"
    "fmt"
    "os"
    "path/filepath"
    "reflect"
    "sync"
    "testing"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

// A single gzip file must be capable of occupying several preparation
// workers. The callbacks intentionally cannot finish until all four
// original batches are prepared, which the old file-level reader cannot do.
func TestLocalFrozenOneSegmentParallelOriginalBatches(t *testing.T){
    root:=t.TempDir()
    rel:="observations-single-large.jsonl.gz"
    raw:=[]byte(cases[sensoringest.Observations].raw+"\n")
    const n=4
    var stored bytes.Buffer
    gz:=gzip.NewWriter(&stored)
    for i:=0;i<n;i++{if _,err:=gz.Write(raw);err!=nil{t.Fatal(err)}}
    if err:=gz.Close();err!=nil{t.Fatal(err)}
    if err:=os.WriteFile(filepath.Join(root,rel),stored.Bytes(),0600);err!=nil{t.Fatal(err)}
    digest:=localTestDigest(stored.Bytes())
    manifest,err:=FrozenArchiveFingerprint(FrozenSummary{StoredSHA256:map[string]string{rel:digest}})
    if err!=nil{t.Fatal(err)}
    s:=LocalFrozenSegment{RelativePath:rel,SHA256:digest,StoredBytes:int64(stored.Len()),Records:n}
    expected:=map[string]*sensorsor.Evidence{}
    for i:=0;i<n;i++{
        wire:=fmt.Sprintf("frozen-v1-%s-%04d",digest[:32],i+1)
        id:=sensorsor.ID("frozen-import-batch-v1",sensorUUID,"observations",wire)
        s.Batches=append(s.Batches,LocalFrozenBatch{UUID:id,WireID:wire,SHA256:localTestDigest(raw),Bytes:len(raw),Records:1})
        prepared,err:=Prepare(Input{SensorID:sensorID,SensorUUID:sensorUUID,Stream:sensoringest.Observations,
            SchemaVersion:"5",WireBatchID:wire,BatchUUID:id,SegmentOrdinalStart:int64(i+1),Payload:raw})
        if err!=nil{t.Fatal(err)}
        expected[id]=prepared.Evidence
    }
    roster:=LocalFrozenRoster{SensorID:sensorID,SensorUUID:sensorUUID,ManifestSHA256:manifest,Files:1,Batches:n,Records:n,Segments:[]LocalFrozenSegment{s}}
    ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
    var mu sync.Mutex
    seen:=map[string]bool{}
    gate:=make(chan struct{})
    summary,err:=StreamLocalFrozenParallel(ctx,root,roster,manifest,2,func(b sensorsor.BatchSQL)error{
        mu.Lock()
        if seen[b.BatchUUID]||!reflect.DeepEqual(b.Evidence,expected[b.BatchUUID]){
            mu.Unlock();return fmt.Errorf("duplicate or changed source identity %s",b.BatchUUID)
        }
        seen[b.BatchUUID]=true
        if len(seen)==n{close(gate)}
        mu.Unlock()
        select{case <-ctx.Done():return ctx.Err();case <-gate:return nil}
    })
    if err!=nil{t.Fatal(err)}
    if summary.Files!=1||summary.Records!=n||summary.Batches!=n||summary.LocalReaderWorkers!=1||summary.LocalPreparationWorkers!=4{
        t.Fatalf("one-segment parallel reconciliation: %+v",summary)
    }
}
