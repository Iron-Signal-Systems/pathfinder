package observationv6

import(
 "bytes"
 "encoding/json"
 "io"
 "strings"
 "testing"
)
func TestArchiveConversionCompleteEvidence(t *testing.T){
 o:=fixture();o.Observed.Network.Protocol="tcp"
 raw,err:=json.Marshal(o);if err!=nil{t.Fatal(err)}
 source:=append(append([]byte{},raw...),'\n')
 input:=bytes.Repeat(source,3)
 var output bytes.Buffer
 stats,err:=ConvertArchive(bytes.NewReader(input),&output);if err!=nil{t.Fatal(err)}
 if stats.Records!=3||stats.SourceBytes!=uint64(len(input))||stats.V6Bytes!=uint64(output.Len())||stats.Kinds["tcp"]!=3||
 len(stats.SourceSHA256)!=64||len(stats.V6SHA256)!=64||stats.V6Bytes>=stats.SourceBytes{t.Fatal(stats)}
 for _,line:=range bytes.Split(bytes.TrimSuffix(output.Bytes(),[]byte{'\n'}),[]byte{'\n'}){
  var r Record;if err=json.Unmarshal(line,&r);err!=nil{t.Fatal(err)}
  got,err:=ToV5(r);if err!=nil{t.Fatal(err)}
  restored,err:=json.Marshal(got);if err!=nil||!bytes.Equal(restored,raw){t.Fatal("changed source",err)}
 }
 for _,bad:=range []string{"",string(raw),"{}\n",strings.Replace(string(source),"\"sensor_id\":","\"unknown\":",1),strings.Replace(string(source),"\"sensor_id\":","\"sensor_id\":\"other\",\"sensor_id\":",1)}{
  if _,err=ConvertArchive(strings.NewReader(bad),io.Discard);err==nil{t.Fatal("incomplete/noncanonical archive accepted")}
 }
}
func BenchmarkObservationEncoding(b *testing.B){
 o:=fixture();o.Observed.Network.Protocol="tcp";o.Observed.Transport.SourcePort=49152;o.Observed.Transport.DestinationPort=443
 b.Run("V5",func(b *testing.B){b.ReportAllocs();for i:=0;i<b.N;i++{if _,err:=json.Marshal(o);err!=nil{b.Fatal(err)}}})
 b.Run("V6",func(b *testing.B){b.ReportAllocs();for i:=0;i<b.N;i++{if _,err:=Encode(o);err!=nil{b.Fatal(err)}}})
}
