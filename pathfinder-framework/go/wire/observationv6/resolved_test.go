package observationv6

import(
 "encoding/json"
 "reflect"
 "testing"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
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
  canonical,_,oracleErr:=DecodeCanonical(raw,"")
  native,u,n,nativeErr:=DecodeResolvedWithTextState(raw,"")
  independent,bu,bn,bErr:=DecodeVerifiedResolvedWithTextState(raw,"")
  if (oracleErr==nil)!=(nativeErr==nil)||(oracleErr==nil)!=(bErr==nil){t.Fatalf("native/oracle acceptance drift: oracle=%v native=%v B=%v",oracleErr,nativeErr,bErr)}
  if oracleErr==nil&&(!reflect.DeepEqual(native,independent)||u!=canonical.UnknownText||n!=canonical.NoRecordText||bu!=u||bn!=n){t.Fatal("native and independent decoded evidence differs")}
 })
}

func TestIndependentNativeSemanticOracle(t *testing.T){
 // Structured mutation exercises valid JSON that byte-oriented fuzzing
 // often rejects before reaching the semantic rules.
 o:=fixture()
 for _,proto:=range []string{"tcp","udp","icmp","unknown"}{
  o.Observed.Network.Protocol=proto
  for _,mutate:=range []func(*Record){
   func(r *Record){},
   func(r *Record){r.UnknownText=1<<63},
   func(r *Record){r.UnknownText=r.NoRecordText},
   func(r *Record){r.Kind="other_l2"},
   func(r *Record){r.Network=nil},
   func(r *Record){r.TCP=&TCP{}},
   func(r *Record){r.UDP=&Ports{}},
   func(r *Record){r.ICMP=&ICMP{}},
   func(r *Record){r.Residual=&v5.Transport{TCPFlags:[]string{}}},
   func(r *Record){r.Residual=&v5.Transport{SourcePort:1,TCPFlags:nil}},
   func(r *Record){r.ARP=&v5.ARP{}},
   func(r *Record){r.DNS=&v5.DNS{}},
   func(r *Record){r.TLS=&v5.TLS{}},
   func(r *Record){r.Enrichment=&v5.Enrichment{}},
   func(r *Record){r.Enrichment=&v5.Enrichment{SourceNames:[]v5.NameRecord{},DestinationNames:[]v5.NameRecord{}}},
   func(r *Record){r.Context.Zone=v5.ValueNotKnown;r.UnknownText &^=1<<6;r.NoRecordText &^=1<<6},
  }{
   r,e:=FromV5(o);if e!=nil{t.Fatal(e)}
   mutate(&r);raw,e:=json.Marshal(r);if e!=nil{t.Fatal(e)}
   _,_,old:=DecodeCanonical(raw,"")
   a,u,n,ae:=DecodeResolvedWithTextState(raw,"")
   b,bu,bn,be:=DecodeVerifiedResolvedWithTextState(raw,"")
   if (old==nil)!=(ae==nil)||(old==nil)!=(be==nil){t.Fatalf("semantic acceptance drift old=%v A=%v B=%v raw=%s",old,ae,be,raw)}
   if old==nil&&(!reflect.DeepEqual(a,b)||u!=bu||n!=bn){t.Fatal("semantic output drift")}
  }
 }
}
func BenchmarkIndependentResolved(b *testing.B){
 o:=fixture();o.Observed.Network.Protocol="tcp"
 raw,e:=Encode(o);if e!=nil{b.Fatal(e)}
 b.Run("legacy_roundtrip",func(b *testing.B){
  b.ReportAllocs()
  for i:=0;i<b.N;i++{if _,_,e:=DecodeCanonical(raw,o.SensorID);e!=nil{b.Fatal(e)}}
 })
 b.Run("independent_native",func(b *testing.B){
  b.ReportAllocs()
  for i:=0;i<b.N;i++{if _,_,_,e:=DecodeVerifiedResolvedWithTextState(raw,o.SensorID);e!=nil{b.Fatal(e)}}
 })
}
