package observationv6

import(
 "encoding/json"
 "reflect"
 "testing"
 v5 "github.com/Iron-Signal-Systems/pathfinder/wire/observation"
)
func TestResolvedDecoderMatchesRoundtripOracle(t *testing.T){
 for _,proto:=range []string{"tcp","udp","icmp","icmpv6","protocol_47","not_known",""}{
  for _,arp:=range []bool{false,true}{
   o:=fixture();o.Observed.Network.Protocol=proto
   if arp{o.Observed.ARP.Operation="request"}
   o.Observed.Transport.SourcePort=123;o.Observed.Transport.DestinationPort=456
   o.Observed.Transport.ICMPType=8;o.Observed.Transport.TCPFlags=nil
   o.Observed.DNS.QueryName="";o.Observed.DNS.QueryType=v5.ValueNotKnown
   o.Context.Zone=v5.ValueNoRecord
   wire,err:=Encode(o);if err!=nil{t.Fatal(err)}
   r,err:=DecodeResolved(wire,o.SensorID);if err!=nil{t.Fatal(proto,arp,err)}
   canonical,old,err:=DecodeCanonical(wire,o.SensorID);if err!=nil{t.Fatal(err)}
   verified,u,n,err:=DecodeVerifiedResolvedWithTextState(wire,o.SensorID)
   if err!=nil||!reflect.DeepEqual(verified,r)||u!=canonical.UnknownText||n!=canonical.NoRecordText{t.Fatal("single-decode verification differs",proto,arp,err)}
   if r.Context!=old.Context||r.Ethernet!=old.Observed.Ethernet||r.Network==nil||*r.Network!=old.Observed.Network||r.TimestampNS!=old.ObservedAt.UnixNano()||r.UnknownText!=0||r.NoRecordText!=0{t.Fatal("resolved view differs",proto,arp)}
  }
 }
}
func TestResolvedDecoderRejectsNoncanonicalBlocks(t *testing.T){
 o:=fixture();o.Observed.Network.Protocol="tcp"
 for _,mutate:=range []func(*Record){
  func(r *Record){r.Kind="udp"},
  func(r *Record){r.UDP=&Ports{}},
  func(r *Record){r.TCP=nil},
  func(r *Record){r.Residual=&v5.Transport{SourcePort:1,TCPFlags:[]string{}}},
  func(r *Record){r.Residual=&v5.Transport{TCPFlags:nil}},
  func(r *Record){r.UnknownText|=1<<63},
  func(r *Record){r.UnknownText|=1},
  func(r *Record){r.Enrichment=&v5.Enrichment{SourceNames:[]v5.NameRecord{},DestinationNames:[]v5.NameRecord{}}},
  func(r *Record){r.Context.Zone=v5.ValueNoRecord;r.UnknownText &^=1<<6;r.NoRecordText &^=1<<6},
 }{
  r,err:=FromV5(o);if err!=nil{t.Fatal(err)}
  mutate(&r);raw,err:=json.Marshal(r);if err!=nil{t.Fatal(err)}
  if _,err=DecodeResolved(raw,o.SensorID);err==nil{t.Fatalf("native admitted invalid wire: %s",raw)}
  if _,_,err=DecodeCanonical(raw,o.SensorID);err==nil{t.Fatalf("oracle admitted invalid wire: %s",raw)}
  if _,_,_,err=DecodeVerifiedResolvedWithTextState(raw,o.SensorID);err==nil{t.Fatalf("single-decode verification admitted invalid wire: %s",raw)}
 }
}
func FuzzResolvedDecoderMatchesOracle(f *testing.F){
 o:=fixture()
 for _,proto:=range []string{"tcp","udp","icmp","unknown"}{
  o.Observed.Network.Protocol=proto;b,err:=Encode(o);if err!=nil{f.Fatal(err)};f.Add(b)
 }
 f.Add([]byte("{}"))
 f.Fuzz(func(t *testing.T,raw []byte){
  if len(raw)>MaxArchiveRecordBytes{return}
  _,_,oracleErr:=DecodeCanonical(raw,"")
  _,nativeErr:=DecodeResolved(raw,"")
  if (oracleErr==nil)!=(nativeErr==nil){t.Fatalf("native/oracle acceptance drift: oracle=%v native=%v",oracleErr,nativeErr)}
 })
}
