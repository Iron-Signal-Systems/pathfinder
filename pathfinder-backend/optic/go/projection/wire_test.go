package projection

import(
 "bytes"
 "crypto/ed25519"
 "strings"
 "testing"
)
func str(s string)*string{return &s}
func fixture(t *testing.T)(Window,Binding,ed25519.PrivateKey){
 t.Helper()
 key:=ed25519.NewKeyFromSeed(bytes.Repeat([]byte{7},32))
 w:=Window{Version:Version,Profile:Profile,Authority:"sor-a",Scope:"c220-optic",Epoch:"00000000-0000-4000-8000-000000000001",Sequence:1,PreviousSHA256:zeroDigest,SensorID:"00000000-0000-4000-8000-000000000002",BatchID:"00000000-0000-4000-8000-000000000003",PayloadSHA256:strings.Repeat("a",64),BatchRecords:3,FirstOrdinal:1}
 for i:=int64(1);i<=2;i++{id,e:=ObservationID(w.BatchID,i);if e!=nil{t.Fatal(e)};w.Records=append(w.Records,Observation{ID:id,Ordinal:i,ObservedNS:1796570000000000000-i,Interface:"eth0"})}
 w.Records[0].SourceIP=str("192.168.20.1");w.Records[0].DestinationIP=str("2001:db8::1");w.Records[0].TLSName=str("Example.ORG.")
 return w,Binding{w.Authority,w.Scope,w.Epoch,key.Public().(ed25519.PublicKey)},key
}
func TestSignedProjectionAndCursor(t *testing.T){
 w,b,key:=fixture(t)
 raw,e:=Sign(w,key);if e!=nil{t.Fatal(e)}
 v,e:=Verify(raw,b);if e!=nil{t.Fatal(e)}
 if v.Window.Records[0].ID!=w.Records[0].ID||*v.Window.Records[0].TLSName!="Example.ORG."||v.Window.Records[1].SourceIP!=nil{t.Fatal("observation semantics changed")}
 c,replay,e:=v.Next(InitialCursor());if e!=nil||replay||c.Sequence!=1{t.Fatal(c,replay,e)}
 if _,replay,e=v.Next(c);e!=nil||!replay{t.Fatal("exact replay",replay,e)}
 w.Sequence=2;w.PreviousSHA256=c.SHA256;w.FirstOrdinal=3;w.Records=w.Records[:1];w.Records[0].Ordinal=3;w.Records[0].ID=observationID(w.BatchID,3)
 raw,e=Sign(w,key);if e!=nil{t.Fatal(e)}
 v2,e:=Verify(raw,b);if e!=nil{t.Fatal(e)}
 if _,_,e=v2.Next(InitialCursor());e==nil{t.Fatal("gap accepted")}
 c2,replay,e:=v2.Next(c);if e!=nil||replay||c2.Sequence!=2{t.Fatal(c2,replay,e)}
 if _,_,e=v.Next(c2);e==nil{t.Fatal("old replay accepted without receipt lookup")}
 v2.Window.Records[0].Interface="changed"
 if _,_,e=v2.Next(c);e==nil{t.Fatal("mutated verified window")}
}
func TestRejectUntrustedProjection(t *testing.T){
 w,b,key:=fixture(t)
 raw,e:=Sign(w,key);if e!=nil{t.Fatal(e)}
 for _,bad:=range [][]byte{append(append([]byte{},raw...),'\n'),bytes.Replace(raw,[]byte("eth0"),[]byte("eth1"),1),make([]byte,MaxBytes+1)}{if _,e=Verify(bad,b);e==nil{t.Fatal("invalid envelope accepted")}}
 wrong:=b;wrong.Scope="other";if _,e=Verify(raw,wrong);e==nil{t.Fatal("wrong scope accepted")}
 wrong=b;wrong.Epoch="00000000-0000-4000-8000-000000000099";if _,e=Verify(raw,wrong);e==nil{t.Fatal("wrong epoch accepted")}
 wrong=b;wrong.PublicKey=ed25519.NewKeyFromSeed(bytes.Repeat([]byte{8},32)).Public().(ed25519.PublicKey);if _,e=Verify(raw,wrong);e==nil{t.Fatal("wrong key accepted")}
 for _,change:=range []func(*Window){
  func(w *Window){w.Records[1].Ordinal=3},
  func(w *Window){w.Records[0].ID=w.Records[1].ID},
  func(w *Window){w.Records[0].SourceIP=str("::ffff:192.0.2.1")},
  func(w *Window){w.Records[0].DestinationIP=str("fe80::1%eth0")},
  func(w *Window){w.Records[0].TLSName=str("not_known")},
  func(w *Window){w.BatchRecords=1},
  func(w *Window){w.Sequence=2},
 }{w,_,key=fixture(t);change(&w);if _,e=Sign(w,key);e==nil{t.Fatal("invalid projection signed")}}
}
