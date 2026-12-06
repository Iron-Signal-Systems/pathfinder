package sensorsor

import(
 "bytes"
 "encoding/json"
 "reflect"
 "testing"
 "time"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
)

func v6ProjectionFixtures(t testing.TB)[]v5.Observation{
 t.Helper()
 var out []v5.Observation
 for _,proto:=range []string{"tcp","udp","icmp","icmpv6","protocol_47",""}{
  for _,withARP:=range []bool{false,true}{
   o:=v5.New();o.SensorID="sensor-a";o.ObservedAt=time.Unix(1796390400,123456789+int64(len(out))).UTC()
   o.TimestampSource=v5.TimestampSourceKernelSoftwareNS
   o.Observed.Interface="br0";o.Observed.InterfaceIndex=3;o.Observed.CapturedLength=128
   o.Context.VLANID=20;o.Context.Zone="";o.Context.Direction="ingress"
   o.Observed.Ethernet.SourceMAC="aa:bb:cc:dd:ee:ff";o.Observed.Ethernet.DestinationMAC="00:11:22:33:44:55"
   o.Observed.Network.Protocol=proto;o.Observed.Network.Family="ipv4";o.Observed.Network.SourceIP="192.0.2.10";o.Observed.Network.DestinationIP="198.51.100.23"
   if proto=="icmpv6"{o.Observed.Network.Family="ipv6";o.Observed.Network.SourceIP="2001:db8::1";o.Observed.Network.DestinationIP="2001:db8::2"}
   if proto==""{o.Observed.Network=v5.New().Observed.Network}
   if withARP{o.Observed.ARP.Operation="request"}
   if proto!=""{o.Observed.Transport.SourcePort=1234;o.Observed.Transport.DestinationPort=53;o.Observed.Transport.ICMPType=8}
   if proto=="tcp"||proto=="udp"{
    o.Observed.DNS.MessageType="response";o.Observed.DNS.QueryName="example.org";o.Observed.DNS.QueryType="A"
    o.Observed.DNS.Questions=[]v5.DNSQuestion{{Name:"example.org",Type:"A"},{Name:"",Type:"AAAA"}}
    dr:=v5.DNSRecord{Name:"example.org",Type:"A",Class:"IN",TTL:120,Value:"198.51.100.23"}
    o.Observed.DNS.Answers=[]v5.DNSRecord{dr};o.Observed.DNS.Authorities=[]v5.DNSRecord{dr};o.Observed.DNS.Additionals=[]v5.DNSRecord{dr}
   }
   if proto=="tcp"{o.Observed.TLS.ClientHelloObserved=true;o.Observed.TLS.SNI="example.org";o.Observed.Transport.TCPFlags=nil}
   out=append(out,o)
  }
 }
 return out
}
func TestV6NativeProjectionMatchesV5Columns(t *testing.T){
 a,b:=NewNative(),NewNative()
 for i,o:=range v6ProjectionFixtures(t){
  old,err:=json.Marshal(o);if err!=nil{t.Fatal(err)}
  raw,err:=v6.Encode(o);if err!=nil{t.Fatal(err)}
  if err=a.AppendValidatedNative("observations",ctx,int64(i+1),old,o.SensorID);err!=nil{t.Fatal(err)}
  if err=b.AppendV6Native(ctx,int64(i+1),raw,o.SensorID);err!=nil{t.Fatal(err)}
  row:=b.Tables["sensor_observation"].NativeRows[i]
  if !bytes.Equal(row[len(row)-1].(json.RawMessage),raw){t.Fatal("raw source changed")}
 }
 if a.Count!=b.Count||!a.First.Equal(b.First)||!a.Last.Equal(b.Last)||len(a.Tables)!=len(b.Tables){t.Fatal("projection totals differ")}
 for name,table:=range a.Tables{
  actual:=b.Tables[name];if actual==nil||len(table.NativeRows)!=len(actual.NativeRows){t.Fatal(name,"row count differs")}
  for i,want:=range table.NativeRows{
   got:=actual.NativeRows[i]
   for j,x:=range want{
    if name=="sensor_observation"&&table.Names[j]=="raw_record"{continue}
    if !reflect.DeepEqual(x,got[j]){t.Fatalf("%s row %d column %s: %v (%T) != %v (%T)",name,i,table.Names[j],x,x,got[j],got[j])}
   }
  }
 }
}
func TestV6NativeRejectBeforeProjection(t *testing.T){
 o:=v6ProjectionFixtures(t)[0];raw,err:=v6.Encode(o);if err!=nil{t.Fatal(err)}
 e:=NewNative()
 if err=e.AppendV6Native(ctx,1,raw,"wrong-sensor");err==nil{t.Fatal("mismatch admitted")}
 o.Observed.Network.SourceIP="invalid";raw,err=v6.Encode(o);if err!=nil{t.Fatal(err)}
 if err=e.AppendV6Native(ctx,1,raw,o.SensorID);err==nil{t.Fatal("invalid address admitted")}
 if e.Count!=0||len(e.Tables)!=0||!e.First.IsZero()||!e.Last.IsZero(){t.Fatal("rejected source changed evidence")}
 if err=New().AppendV6Native(ctx,1,raw,o.SensorID);err==nil{t.Fatal("legacy projection admitted")}
}
func BenchmarkNativeObservationProjectionV5V6(b *testing.B){
 o:=v6ProjectionFixtures(b)[0]
 old,_:=json.Marshal(o);raw,_:=v6.Encode(o)
 for _,mode:=range []string{"V5","V6"}{b.Run(mode,func(b *testing.B){
  b.ReportAllocs()
  for i:=0;i<b.N;i++{
   e:=NewNativeBorrowedRaw()
   var err error
   if mode=="V5"{err=e.AppendValidatedNative("observations",ctx,1,old,o.SensorID)}else{err=e.AppendV6Native(ctx,1,raw,o.SensorID)}
   if err!=nil{b.Fatal(err)}
  }
 })}
}
