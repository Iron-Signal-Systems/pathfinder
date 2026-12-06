package projection

import (
 "bytes"
 "context"
 "encoding/json"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
)

func fixture(t *testing.T,at time.Time,iface string,version string)[]byte{
 t.Helper()
 o:=v5.New()
 o.SensorID="sensor-a";o.ObservedAt=at;o.Observed.Interface=iface;o.Observed.InterfaceIndex=2;o.Context.VLANID=20
 o.Observed.Network.Protocol="tcp";o.Observed.Network.DestinationIP="2001:0db8::1"
 o.Observed.TLS=v5.TLS{ClientHelloObserved:true,SNI:"Example.COM."}
 o.Observed.DNS.MessageType="response"
 o.Observed.DNS.QueryName="different.example"
 o.Observed.DNS.Answers=[]v5.DNSRecord{
  {Class:"IN",Name:"EXAMPLE.com.",Type:"A",Value:"192.0.2.4"},
  {Class:"IN",Name:"example.com",Type:"A",Value:"192.0.2.4"},
  {Class:"IN",Name:"example.com",Type:"AAAA",Value:"2001:db8:0:0::4"},
  {Class:"IN",Name:"different.example",Type:"CNAME",Value:"example.com"},
  {Class:"IN",Name:"wrong.example",Type:"A",Value:"2001:db8::4"},
 }
 o.Observed.DNS.Additionals=[]v5.DNSRecord{{Class:"IN",Name:"ignored.example",Type:"A",Value:"192.0.2.9"}}
 o.Observed.DNS.ResponseAddresses=[]string{"192.0.2.99"}
 var b []byte;var e error
 if version=="6"{b,e=v6.Encode(o)}else{b,e=json.Marshal(o)}
 if e!=nil{t.Fatal(e)}
 return append(b,'\n')
}
func TestTypedRelationshipsAndUTC(t *testing.T){
 for _,v:=range []string{"5","6"}{t.Run(v,func(t *testing.T){
  a,e:=New(context.Background(),"sensor-a",sensoringest.Observations,v,4,100);if e!=nil{t.Fatal(e)}
  first:=time.Date(2026,12,6,12,59,59,123456789,time.UTC)
  last:=first.Add(100*time.Nanosecond)
  var data []byte
  for _,b:=range [][]byte{fixture(t,last,"eth0",v),fixture(t,first,"eth0",v),fixture(t,first.Add(time.Second),"eth0",v),fixture(t,first,"eth1",v)}{data=append(data,b...)}
  for len(data)>0{n:=17;if len(data)<n{n=len(data)};if _,e=a.Write(data[:n]);e!=nil{t.Fatal(e)};data=data[n:]}
  r,e:=a.Finish();if e!=nil{t.Fatal(e)}
  if r.Records!=4||r.Coverage!="supported"||len(r.Rows)!=9{t.Fatal(r)}
  totals:=map[string]int64{}
  for _,x:=range r.Rows{
   if x.Name!="example.com"||x.Sensor!="sensor-a"||x.VLAN!=20||x.InterfaceIndex!=2{t.Fatal(x)}
   if x.IP!="192.0.2.4"&&x.IP!="2001:db8::4"&&x.IP!="2001:db8::1"{t.Fatal(x)}
   totals[x.Kind]+=x.Count
   if x.Interface=="eth0"&&x.Hour==utcHour(first.UnixNano())&&(x.Count!=2||x.FirstNS!=first.UnixNano()||x.LastNS!=last.UnixNano()){t.Fatal(x)}
  }
  for _,k:=range []string{SNI,DNSA,DNSAAAA}{if totals[k]!=4{t.Fatal(totals)}}
 })}
 if utcHour(-1)!=-1||utcHour(-hourNS)!=-1||utcHour(-hourNS-1)!=-2{t.Fatal("negative hour")}
}
func TestBoundedIncompleteAndUnsupported(t *testing.T){
 now:=time.Now().UTC()
 a,e:=New(context.Background(),"sensor-a",sensoringest.Observations,"6",1,1);if e!=nil{t.Fatal(e)}
 if _,e=a.Write(fixture(t,now,"eth0","6"));e==nil{t.Fatal("capacity not enforced")}
 if _,e=a.Finish();e==nil{t.Fatal("partial result exposed")}
 a,e=New(context.Background(),"sensor-a",sensoringest.Observations,"6",1,100);if e!=nil{t.Fatal(e)}
 if _,e=a.Write(bytes.TrimSuffix(fixture(t,now,"eth0","6"),[]byte{'\n'}));e!=nil{t.Fatal(e)}
 if _,e=a.Finish();e==nil{t.Fatal("unterminated original accepted")}
 a,e=New(context.Background(),"sensor-a",sensoringest.Identity,"1",1,100);if e!=nil{t.Fatal(e)}
 if _,e=a.Write([]byte("{}\n"));e!=nil{t.Fatal(e)}
 r,e:=a.Finish();if e!=nil||r.Coverage!="unsupported_stream"||r.Records!=1||len(r.Rows)!=0{t.Fatal(r,e)}
}
