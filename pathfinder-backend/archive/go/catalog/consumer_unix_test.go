//go:build freebsd || linux

package catalog

import (
 "context"
 "os"
 "os/exec"
 "path/filepath"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/archive/go/custody"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/jackc/pgx/v5"
)

func TestCatalogTransactionAndAck(t *testing.T){
 dsn:=os.Getenv("PATHFINDER_ARCHIVE_TEST_DSN")
 if dsn==""{t.Skip("disposable catalog DSN not supplied")}
 codec,e:=exec.LookPath("zstd");if e!=nil{t.Fatal(e)}
 ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second);defer cancel()
 db,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer db.Close(context.Background())
 parent:=t.TempDir()
 mk:=func(name string)string{p:=filepath.Join(parent,name);if e:=os.Mkdir(p,0750);e!=nil{t.Fatal(e)};return p}
 root,ready,feed,proofs,acks:=mk("cold"),mk("ready"),mk("feed"),mk("proofs"),mk("acks")
 s,e:=custody.Open(custody.Config{Root:root,ReadyRoot:ready,CompletionRoot:feed,ZstdPath:codec,MinFreeBytes:1});if e!=nil{t.Fatal(e)};defer s.Close()
 receiver,e:=sensoringest.OpenReadyCustodyV6(ready);if e!=nil{t.Fatal(e)}
 v,e:=custody.OpenVerifier(custody.VerifierConfig{ArchiveRoot:root,ReadyRoot:ready,ProofRoot:proofs,ZstdPath:codec});if e!=nil{t.Fatal(e)}
 raw:=[]byte(`{"observed_at":"2026-12-05T10:45:25Z","schema_version":"1","record_type":"endpoint_identity_snapshot","endpoints":[]}`+"\n")
 b:=sensoringest.Batch{SensorID:"catalog-integration",Stream:sensoringest.Identity,SchemaVersion:"1",BatchID:"original",Payload:raw}
 if _,e=receiver.Preserve(b);e!=nil{t.Fatal(e)}
 key,e:=sensoringest.ReadyKey(b.SensorID,b.Stream,b.BatchID);if e!=nil{t.Fatal(e)}
 if _,_,e=s.ArchiveAndPublish(ctx,ready,key);e!=nil{t.Fatal(e)}
 c,e:=New(Config{ArchiveRoot:root,CompletionRoot:feed,ProofRoot:proofs,AckRoot:acks},db);if e!=nil{t.Fatal(e)}
 report:=func(key string,e error){t.Errorf("%s: %v",key,e)}
 pass,e:=c.Pass(ctx,report);if e!=nil||pass.Waiting!=1||pass.Registered!=0{t.Fatal(pass,e)}
 if _,e=v.VerifyPublished(ctx,feed,key);e!=nil{t.Fatal(e)}
 a,e:=c.Register(ctx,key);if e!=nil{t.Fatal(e)}
 var count int
 if e=db.QueryRow(ctx,"SELECT count(*) FROM archive_catalog.original_lookup WHERE original_key=$1 AND membership_complete",key).Scan(&count);e!=nil||count!=1{t.Fatal(count,e)}
 path:=filepath.Join(acks,key+AckSuffix)
 if e=os.Remove(path);e!=nil{t.Fatal(e)}
 again,e:=c.Register(ctx,key);if e!=nil||again!=a{t.Fatal("commit-before-ack recovery",again,e)}
 if e=db.QueryRow(ctx,"SELECT count(*) FROM archive_catalog.archive_availability_event WHERE original_key=$1",key).Scan(&count);e!=nil||count!=1{t.Fatal(count,e)}
 if _,e=os.Stat(filepath.Join(ready,key+".ndjson"));e!=nil{t.Fatal("READY altered",e)}
 if _,e=New(Config{ArchiveRoot:root,CompletionRoot:feed,ProofRoot:proofs,AckRoot:proofs},db);e==nil{t.Fatal("overlapping roots allowed")}
}
