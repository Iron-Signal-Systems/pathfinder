package sensorc1

import (
    "context"
    "os"
    "path/filepath"
    "sync"
    "testing"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

func TestLocalFrozenParallelReadersPreserveRoster(t *testing.T){
    root,r:=localRosterFixture(t,sensoringest.Observations,true)
    other,r2:=localRosterFixture(t,sensoringest.Conntrack,true)
    s:=r2.Segments[0]
    data,err:=os.ReadFile(filepath.Join(other,s.RelativePath));if err!=nil{t.Fatal(err)}
    dest:=filepath.Join(root,s.RelativePath)
    if err=os.MkdirAll(filepath.Dir(dest),0700);err!=nil{t.Fatal(err)}
    if err=os.WriteFile(dest,data,0600);err!=nil{t.Fatal(err)}
    r.Segments=append(r.Segments,s)
    r.Files+=r2.Files;r.Batches+=r2.Batches;r.Records+=r2.Records
    r.ManifestSHA256,err=FrozenArchiveFingerprint(FrozenSummary{StoredSHA256:map[string]string{
        r.Segments[0].RelativePath:r.Segments[0].SHA256,s.RelativePath:s.SHA256,
    }})
    if err!=nil{t.Fatal(err)}
    ctx,cancel:=context.WithTimeout(context.Background(),3*time.Second);defer cancel()
    gate:=make(chan struct{})
    var mu sync.Mutex
    seen:=map[string]bool{}
    summary,err:=StreamLocalFrozenParallel(ctx,root,r,r.ManifestSHA256,2,func(b sensorsor.BatchSQL)error{
        mu.Lock()
        seen[b.BatchUUID]=true
        if len(seen)==2{close(gate)}
        mu.Unlock()
        select{case <-ctx.Done():return ctx.Err();case <-gate:return nil}
    })
    if err!=nil{t.Fatal(err)}
    if len(seen)!=2||summary.Files!=2||summary.Batches!=2||summary.Records!=2||
        summary.ByStream[sensoringest.Observations]!=1||summary.ByStream[sensoringest.Conntrack]!=1{
        t.Fatalf("parallel replay mismatch: %+v seen=%v",summary,seen)
    }
}
