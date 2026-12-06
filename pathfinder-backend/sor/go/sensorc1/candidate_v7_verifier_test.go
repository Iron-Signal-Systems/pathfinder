package sensorc1
import(
 "net/netip"
 "strings"
 "testing"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/jackc/pgx/v5/pgtype"
)
func TestCandidateBCursorRoster(t *testing.T){
 schema:=sensorsor.CandidateControlColumns()
 for _,name:=range sensorsor.CandidateControlCopyOrder{
  q,err:=candidateBQuery(name,schema[name]);if err!=nil{t.Fatal(name,err)}
  if strings.Count(q,"$1::text::uuid")!=1||!strings.Contains(q,"ORDER BY o.record_ordinal")||len("pf_v7_"+name)>63{t.Fatal(name,q)}
 }
 q,err:=candidateBQuery("sensor_observation_dhcp_v6_option",schema["sensor_observation_dhcp_v6_option"]);if err!=nil||!strings.HasSuffix(q,"o.record_ordinal,d.message_ordinal,d.option_ordinal"){t.Fatal(q,err)}
}
func TestCandidateBArrayProof(t *testing.T){
 m:=pgtype.NewMap()
 for _,tc:=range []struct{oid uint32;want,changed any}{
  {pgtype.ByteaArrayOID,[][]byte{{0,1},{}},[][]byte{{0,2},{}}},
  {pgtype.InetArrayOID,[]netip.Addr{netip.MustParseAddr("2001:db8::1")},[]netip.Addr{netip.MustParseAddr("2001:db8::2")}},
  {pgtype.Int4ArrayOID,[]int32{0,65535},[]int32{65535,0}},
 }{
  raw,err:=m.Encode(tc.oid,pgtype.BinaryFormatCode,tc.want,nil);if err!=nil{t.Fatal(err)}
  ok,err:=candidateBArrayEqual(m,tc.oid,tc.want,raw);if err!=nil||!ok{t.Fatal(tc.oid,err)}
  ok,err=candidateBArrayEqual(m,tc.oid,tc.changed,raw);if err!=nil||ok{t.Fatal("changed array accepted",tc.oid,err)}
 }
}
