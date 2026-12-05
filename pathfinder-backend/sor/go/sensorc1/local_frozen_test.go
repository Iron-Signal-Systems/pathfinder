package sensorc1

import (
    "bytes"
    "compress/gzip"
    "context"
    "crypto/sha256"
    "encoding/hex"
    "fmt"
    "os"
    "path/filepath"
    "reflect"
    "testing"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

func localTestDigest(raw []byte)string {
    h:=sha256.Sum256(raw)
    return hex.EncodeToString(h[:])
}

func localRosterFixture(t *testing.T, stream sensoringest.Stream, compressed bool)(string,LocalFrozenRoster){
    t.Helper()
    root:=t.TempDir()
    rel:=map[sensoringest.Stream]string{
        sensoringest.Observations:"observations-fixture",
        sensoringest.Conntrack:"conntrack/conntrack-fixture",
        sensoringest.Identity:"identity/endpoint-identity-fixture",
        sensoringest.Health:"health/health-fixture",
    }[stream]
    raw:=[]byte(cases[stream].raw+"\n")
    stored:=raw
    if compressed{
        var buf bytes.Buffer
        gz:=gzip.NewWriter(&buf)
        if _,err:=gz.Write(raw);err!=nil{t.Fatal(err)}
        if err:=gz.Close();err!=nil{t.Fatal(err)}
        stored=buf.Bytes()
        rel+=".jsonl.gz"
    }else{rel+=".jsonl.active"}
    path:=filepath.Join(root,rel)
    if err:=os.MkdirAll(filepath.Dir(path),0700);err!=nil{t.Fatal(err)}
    if err:=os.WriteFile(path,stored,0600);err!=nil{t.Fatal(err)}
    digest:=localTestDigest(stored)
    wire:=fmt.Sprintf("frozen-v1-%s-0001",digest[:32])
    id:=sensorsor.ID("frozen-import-batch-v1",sensorUUID,string(stream),wire)
    manifest,err:=FrozenArchiveFingerprint(FrozenSummary{StoredSHA256:map[string]string{rel:digest}})
    if err!=nil{t.Fatal(err)}
    return root,LocalFrozenRoster{SensorID:sensorID,SensorUUID:sensorUUID,
        ManifestSHA256:manifest,Files:1,Batches:1,Records:1,
        Segments:[]LocalFrozenSegment{{RelativePath:rel,SHA256:digest,StoredBytes:int64(len(stored)),
            Records:1,Batches:[]LocalFrozenBatch{{UUID:id,WireID:wire,SHA256:localTestDigest(raw),Bytes:len(raw),Records:1}}}},
    }
}

func TestLocalFrozenAllFamiliesMatchOriginalProjection(t *testing.T){
    for _,stream:=range []sensoringest.Stream{sensoringest.Observations,sensoringest.Conntrack,sensoringest.Identity,sensoringest.Health}{
        for _,compressed:=range []bool{false,true}{
            t.Run(fmt.Sprintf("%s/gzip=%t",stream,compressed),func(t *testing.T){
                root,r:=localRosterFixture(t,stream,compressed)
                var legacy Prepared
                _,err:=ReplayFrozen(root,sensorID,sensorUUID,func(p Prepared)error{legacy=p;return nil})
                if err!=nil{t.Fatal(err)}
                var calls int
                result,err:=StreamLocalFrozen(context.Background(),root,r,r.ManifestSHA256,func(b sensorsor.BatchSQL)error{
                    calls++
                    if b.BatchUUID!=legacy.BatchUUID || b.WireBatchID!=legacy.WireBatchID ||
                        b.SHA!=legacy.PayloadSHA256 || b.Bytes!=legacy.PayloadBytes ||
                        !reflect.DeepEqual(b.Evidence,legacy.Evidence){
                        t.Fatal("local direct projection changed original identity or evidence")
                    }
                    return nil
                })
                if err!=nil{t.Fatal(err)}
                if calls!=1 || result.Files!=1 || result.Batches!=1 || result.Records!=1 ||
                    result.ByStream[stream]!=1{t.Fatalf("bad reconciliation: %+v",result)}
            })
        }
    }
}

func TestLocalFrozenRejectsBeforeAdmission(t *testing.T){
    for _,tc:=range []struct{name string; change func(*testing.T,string,*LocalFrozenRoster)}{
        {"wrong pin",func(t *testing.T,root string,r *LocalFrozenRoster){r.ManifestSHA256=localTestDigest([]byte("bad"))}},
        {"wrong batch digest",func(t *testing.T,root string,r *LocalFrozenRoster){r.Segments[0].Batches[0].SHA256=localTestDigest([]byte("bad"))}},
        {"wrong batch UUID",func(t *testing.T,root string,r *LocalFrozenRoster){r.Segments[0].Batches[0].UUID=sensorUUID}},
        {"wrong totals",func(t *testing.T,root string,r *LocalFrozenRoster){r.Records++}},
        {"tampered source",func(t *testing.T,root string,r *LocalFrozenRoster){
            path:=filepath.Join(root,r.Segments[0].RelativePath)
            raw,err:=os.ReadFile(path);if err!=nil{t.Fatal(err)}
            raw[10]^=1
            if err=os.WriteFile(path,raw,0600);err!=nil{t.Fatal(err)}
        }},
        {"extra segment",func(t *testing.T,root string,r *LocalFrozenRoster){
            if err:=os.WriteFile(filepath.Join(root,"observations-unexpected.jsonl.active"),[]byte("{}\n"),0600);err!=nil{t.Fatal(err)}
        }},
        {"missing segment",func(t *testing.T,root string,r *LocalFrozenRoster){
            if err:=os.Remove(filepath.Join(root,r.Segments[0].RelativePath));err!=nil{t.Fatal(err)}
        }},
    }{
        t.Run(tc.name,func(t *testing.T){
            root,r:=localRosterFixture(t,sensoringest.Observations,false)
            pin:=r.ManifestSHA256
            tc.change(t,root,&r)
            calls:=0
            _,err:=StreamLocalFrozen(context.Background(),root,r,pin,func(b sensorsor.BatchSQL)error{calls++;return nil})
            if err==nil || calls!=0{t.Fatalf("bad source admitted: calls=%d err=%v",calls,err)}
        })
    }
}
