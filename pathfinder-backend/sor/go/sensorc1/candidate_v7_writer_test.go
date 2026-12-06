package sensorc1
import(
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "net/netip"
 "testing"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 protocol "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationprotocol"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
 v7 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv7"
 "github.com/jackc/pgx/v5/pgtype"
)
func TestCandidateCopyTypes(t *testing.T){
 for _,tc:=range []struct{oid uint32;v any}{{pgtype.ByteaOID,[]byte{0,1}},{pgtype.ByteaArrayOID,[][]byte{{0,1},{} }},{pgtype.InetArrayOID,[]netip.Addr{netip.MustParseAddr("2001:db8::1")}},{pgtype.Int4ArrayOID,[]int32{0,65535}}}{
  value,err:=localNativeCopyValue(make(localValueCache),tc.oid,tc.v,true);if err!=nil{t.Fatal(err)}
  if _,err=pgtype.NewMap().Encode(tc.oid,pgtype.BinaryFormatCode,value,nil);err!=nil{t.Fatal(tc.oid,err)}
 }
 table:=&sensorsor.Columns{Names:[]string{"bytes"},NativeRows:[][]any{{make([]byte,localCopyMaxBytes)}}}
 if _,_,err:=localCopyChunkEnd(table,0);err==nil{t.Fatal("oversized bytea accepted")}
}
func TestCandidateOriginalProof(t *testing.T){
 at:=time.Unix(1796500000,123).UTC()
 var raw []byte
 for i:=0;i<3;i++{
  r:=v6.Record{SchemaVersion:v6.Version,Kind:"other_l2",SensorID:"sensor",Ethernet:v5.Ethernet{EtherType:"lldp",FrameFormat:"ethernet_ii",LLCProtocol:v5.ValueNoRecord}}
  b,err:=v7.AppendNative(nil,&r,protocol.FrameProtocols{State:protocol.Complete,LLDP:&protocol.LLDP{State:protocol.Truncated,TLVs:[]protocol.LLDPTLV{}}},at);if err!=nil{t.Fatal(err)}
  raw=append(raw,b...);raw=append(raw,'\n')
 }
 sum:=sha256.Sum256(raw)
 e:=sensorsor.NewRelationalNative();e.Count=3;e.First=at;e.Last=at
 plan:=sensorsor.BatchSQL{SensorUUID:"00000000-0000-0000-0000-000000000001",BatchUUID:"00000000-0000-0000-0000-000000000002",Bytes:len(raw),SHA:hex.EncodeToString(sum[:]),Evidence:e}
 windows,count:=0,0
 emit:=func(e *sensorsor.Evidence)error{windows++;count+=e.Count;return nil}
 if err:=projectCandidateOriginal(context.Background(),bytes.NewReader(raw),plan,"sensor",2,liveProjectionSourceBytes,emit);err!=nil||windows!=2||count!=3{t.Fatal(windows,count,err)}
 plan.SHA=string(make([]byte,64))
 if err:=projectCandidateOriginal(context.Background(),bytes.NewReader(raw),plan,"sensor",2,liveProjectionSourceBytes,emit);err==nil{t.Fatal("bad digest")}
}
