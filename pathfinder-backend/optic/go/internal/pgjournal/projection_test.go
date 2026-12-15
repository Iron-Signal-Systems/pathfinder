package pgjournal

import (
 "bytes"
 "context"
 "crypto/ed25519"
 "encoding/hex"
 "os"
 "strings"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/projection"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/publisher"
)

func TestProjectionSocketIntegration(t *testing.T){
 dir:=os.Getenv("OPTIC_TEST_SOCKET_DIR")
 if dir==""{t.Skip("requires disposable PostgreSQL 18 projection fixture")}
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 db,e:=connectRevision(ctx,dir,5432,2,5*time.Second,27);if e!=nil{t.Fatal(e)};defer db.Close()
 seed,e:=hex.DecodeString("9d61b19deffd5a60ba844af492ec2cc44449c5697b326919703bac031cae7f60");if e!=nil{t.Fatal(e)}
 key:=ed25519.NewKeyFromSeed(seed)
 j:=ProjectionJournal{DB:db}
 b:=ProjectionBinding{"projection-fixture","ci-optic","00000000-0000-4000-8000-000000000010"}
 w:=projection.Window{Version:projection.Version,Profile:projection.Profile,Authority:b.Authority,Scope:b.Scope,Epoch:b.Epoch,Sequence:1,PreviousSHA256:strings.Repeat("0",64),SensorID:"00000000-0000-4000-8000-000000000011",BatchID:"00000000-0000-4000-8000-000000000012",PayloadSHA256:strings.Repeat("a",64),BatchRecords:3,FirstOrdinal:1}
 ip4,ip6,proto,dns,sni:="192.0.2.1","2001:db8::1","tcp","Example.ORG.","example.org"
 port:=uint16(443)
 id,e:=projection.ObservationID(w.BatchID,1);if e!=nil{t.Fatal(e)}
 w.Records=[]projection.Observation{{ID:id,Ordinal:1,ObservedNS:1796570000000000001,Interface:"eth0",SourceIP:&ip4,DestinationIP:&ip6,Protocol:&proto,DestinationPort:&port,DNSQuery:&dns,TLSName:&sni}}
 sign:=func(v projection.Window)[]byte{t.Helper();raw,e:=projection.Sign(v,key);if e!=nil{t.Fatal(e)};return raw}
 accept:=func(raw []byte,seq int64,n int,replay bool){t.Helper();receipt,e:=j.Accept(ctx,b,raw);if e!=nil||receipt.Sequence!=seq||receipt.RecordCount!=n||receipt.Replayed!=replay{t.Fatal(receipt,e)}}
 reject:=func(raw []byte){t.Helper();if receipt,e:=j.Accept(ctx,b,raw);e==nil{t.Fatal("invalid window accepted",receipt)}}
 verify:=func(raw []byte)projection.Verified{t.Helper();v,e:=projection.Verify(raw,projection.Binding{Authority:b.Authority,Scope:b.Scope,Epoch:b.Epoch,PublicKey:key.Public().(ed25519.PublicKey)});if e!=nil{t.Fatal(e)};return v}
 raw1:=sign(w)
 reject(bytes.Replace(raw1,[]byte("eth0"),[]byte("eth1"),1))
 wrong:=ed25519.NewKeyFromSeed(bytes.Repeat([]byte{9},32))
 bad,e:=projection.Sign(w,wrong);if e!=nil{t.Fatal(e)};reject(bad)
 disabled:=b;disabled.Authority="projection-disabled";dw:=w;dw.Authority=disabled.Authority
 if _,e=j.Accept(ctx,disabled,sign(dw));e==nil{t.Fatal("disabled enrollment accepted")}
 accept(raw1,1,1,false);accept(raw1,1,1,true)
 digest1:=verify(raw1).SHA256
 conflict:=w;conflict.Records=append([]projection.Observation(nil),w.Records...);conflict.Records[0].Interface="eth1";reject(sign(conflict))
 w.Sequence=2;w.PreviousSHA256=digest1;w.FirstOrdinal=3
 id,e=projection.ObservationID(w.BatchID,3);if e!=nil{t.Fatal(e)}
 w.Records=[]projection.Observation{{ID:id,Ordinal:3,ObservedNS:1796570000000000000,Interface:"eth0"}}
 reject(sign(w)) // missing original ordinal 2
 w.FirstOrdinal=2
 id,e=projection.ObservationID(w.BatchID,2);if e!=nil{t.Fatal(e)}
 w.Records=append([]projection.Observation{{ID:id,Ordinal:2,ObservedNS:1796569999999999999,Interface:"eth0"}},w.Records...)
 gap:=w;gap.Sequence=3;reject(sign(gap))
 chain:=w;chain.PreviousSHA256=strings.Repeat("b",64);reject(sign(chain))
 changed:=w;changed.PayloadSHA256=strings.Repeat("c",64);reject(sign(changed))
 raw2:=sign(w);accept(raw2,2,2,false);accept(raw1,1,1,true);accept(raw2,2,2,true)
 w.Sequence=3;w.PreviousSHA256=verify(raw2).SHA256
 reject(sign(w)) // original batch already complete
 // Exercise the committed-receipt acknowledgment path against real PG.
 pendingDir,ackDir:=t.TempDir(),t.TempDir()
 if e=publisher.Publish(pendingDir,raw2);e!=nil{t.Fatal(e)}
 ackKey:=ed25519.NewKeyFromSeed(bytes.Repeat([]byte{10},32))
 receipt,e:=j.AcceptAndAcknowledge(ctx,b,pendingDir,ackDir,ackKey)
 if e!=nil||!receipt.Replayed||receipt.Sequence!=2{t.Fatal(receipt,e)}
 ackRaw,e:=publisher.ReadAck(ackDir);if e!=nil{t.Fatal(e)}
 if e=projection.VerifyAck(ackRaw,ackKey.Public().(ed25519.PublicKey),verify(raw2));e!=nil{t.Fatal(e)}
 var count int
 for _,table:=range []string{"projection_binding","projection_batch","projection_receipt","projected_observation"}{
  if e=db.QueryRowContext(ctx,"SELECT count(*) FROM optic_correlation."+table).Scan(&count);e==nil{t.Fatal("runtime has direct projection access",table)}
 }
}
