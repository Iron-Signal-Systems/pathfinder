package sensorc1

import (
    "os"
    "path/filepath"
    "testing"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

func secondPrepared(t *testing.T,stream sensoringest.Stream)Prepared{
    t.Helper()
    in:=inputFor(stream)
    in.WireBatchID="batch-b"
    in.BatchUUID=sensorsor.ID("frozen-import-batch-v1",in.SensorUUID,string(stream),in.WireBatchID)
    p,err:=Prepare(in)
    if err!=nil{t.Fatal(err)}
    return p
}

func TestFamilyBundleRAMPreserveIdentity(t *testing.T){
    root:=t.TempDir()
    if err:=os.Chmod(root,0700);err!=nil{t.Fatal(err)}
    one,err:=Prepare(inputFor(sensoringest.Observations));if err!=nil{t.Fatal(err)}
    two:=secondPrepared(t,sensoringest.Observations)
    bundle:=Bundle{Format:BundleFormat,Stream:sensoringest.Observations,
        Batches:[]Prepared{one,two},SourceBytes:one.PayloadBytes+two.PayloadBytes,
        Records:one.Evidence.Count+two.Evidence.Count}
    ref,err:=PublishBundle(root,bundle);if err!=nil{t.Fatal(err)}
    if ref.Batches!=2||ref.Records!=2{t.Fatalf("bad reference %+v",ref)}
    got,err:=ReadBundle(root,ref);if err!=nil{t.Fatal(err)}
    if got.Batches[0].BatchUUID!=one.BatchUUID||got.Batches[1].BatchUUID!=two.BatchUUID{
        t.Fatal("source batches were merged or reordered")
    }
    for _,p:=range got.Batches{
        if len(p.Evidence.Tables["sensor_dns_question"].Rows)!=1 ||
           len(p.Evidence.Tables["sensor_dns_record"].Rows)!=1{
            t.Fatal("source observation DNS child evidence not retained")
        }
    }
    // RAM publication/reading is not SQL COMMIT and must not reclaim files.
    if _,err:=os.Stat(filepath.Join(root,ref.Name));err!=nil{t.Fatal(err)}
    bad:=ref
    bad.Name="../outside"
    if _,err:=ReadBundle(root,bad);err==nil{t.Fatal("path traversal accepted")}
    bad=ref
    bad.SHA256="ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"
    if _,err:=ReadBundle(root,bad);err==nil{t.Fatal("checksum mismatch accepted")}
    bad=ref
    bad.Records=3
    if _,err:=ReadBundle(root,bad);err==nil{t.Fatal("record mismatch accepted")}
}

func TestFamilyBundleRejectsConflicts(t *testing.T){
    a,err:=Prepare(inputFor(sensoringest.Conntrack));if err!=nil{t.Fatal(err)}
    b,err:=Prepare(inputFor(sensoringest.Health));if err!=nil{t.Fatal(err)}
    for name,bundle:=range map[string]Bundle{
        "duplicate original batch":{Format:BundleFormat,Stream:sensoringest.Conntrack,Batches:[]Prepared{a,a},SourceBytes:2*a.PayloadBytes,Records:2},
        "mixed family":{Format:BundleFormat,Stream:sensoringest.Conntrack,Batches:[]Prepared{a,b},SourceBytes:a.PayloadBytes+b.PayloadBytes,Records:2},
        "incorrect row count":{Format:BundleFormat,Stream:sensoringest.Conntrack,Batches:[]Prepared{a},SourceBytes:a.PayloadBytes,Records:2},
    }{
        t.Run(name,func(t *testing.T){
            if err:=bundle.Validate();err==nil{t.Fatal("invalid bundle accepted")}
        })
    }
}

// Exercise the remaining fixture boundary instead of the retired single-record
// handoff or cross-jail group publication.
func TestBundleRefusesUnsafeRootAndChangedObject(t *testing.T){
    root:=t.TempDir()
    p,err:=Prepare(inputFor(sensoringest.Health))
    if err!=nil{t.Fatal(err)}
    b:=Bundle{Format:BundleFormat,Stream:p.Stream,Batches:[]Prepared{p},
        SourceBytes:p.PayloadBytes,Records:p.Evidence.Count}
    if err:=os.Chmod(root,0777);err!=nil{t.Fatal(err)}
    if _,err:=PublishBundle(root,b);err==nil{t.Fatal("accepted world-accessible root")}
    if err:=os.Chmod(root,0700);err!=nil{t.Fatal(err)}
    ref,err:=PublishBundle(root,b);if err!=nil{t.Fatal(err)}
    path:=filepath.Join(root,ref.Name)
    raw,err:=os.ReadFile(path);if err!=nil{t.Fatal(err)}
    raw[len(raw)-1]^=1
    if err:=os.WriteFile(path,raw,0640);err!=nil{t.Fatal(err)}
    if _,err:=ReadBundle(root,ref);err==nil{t.Fatal("accepted modified fixture")}
}
