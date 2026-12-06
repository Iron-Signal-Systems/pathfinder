// Package projection extracts direct, typed relationships from a verified
// original. All output is provisional until the source reader succeeds.
package projection

import (
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "fmt"
 "net/netip"
 "sort"
 "strings"
 "time"

 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
)

const Version = 1
const DefaultMaxKeys = 250000
const hourNS = int64(time.Hour)
const (
 SNI = "sni_destination"
 DNSA = "dns_answer_a"
 DNSAAAA = "dns_answer_aaaa"
)

type Key struct {
 Sensor, Interface string
 InterfaceIndex, VLAN int
 Kind, Name, IP string
 Hour int64 // UTC Unix hour, including negative epochs
}
type Row struct {
 Key
 Count, FirstNS, LastNS int64
}
type Result struct {
 Records int64
 Coverage string // supported or unsupported_stream
 Rows []Row
}
type Aggregator struct {
 ctx context.Context
 sensor, version string
 stream sensoringest.Stream
 expected, records int64
 maxKeys int
 rows map[Key]Row
 tail []byte
 failed error
 finished bool
}

func New(ctx context.Context,sensor string,stream sensoringest.Stream,version string,expected int64,maxKeys int)(*Aggregator,error){
 if ctx==nil||sensor==""||len(sensor)>128||expected<1||expected>1000000||maxKeys<1||maxKeys>1000000{return nil,errors.New("invalid projection bounds")}
 switch stream{
 case sensoringest.Observations: if version!="5"&&version!="6"{return nil,errors.New("unsupported observation version")}
 case sensoringest.Conntrack,sensoringest.Identity: if version!="1"{return nil,errors.New("unsupported stream version")}
 case sensoringest.Health: if version!="2"{return nil,errors.New("unsupported health version")}
 default:return nil,errors.New("unknown stream")
 }
 return &Aggregator{ctx:ctx,sensor:sensor,stream:stream,version:version,expected:expected,maxKeys:maxKeys,rows:make(map[Key]Row)},nil
}
func utcHour(ns int64)int64{
 h:=ns/hourNS
 if ns%hourNS<0{h--}
 return h
}
// DNS owners may have underscores; SNI uses hostname labels only.
// No suffix guessing, resolver enrichment, wildcard or Unicode folding.
func name(s string,dns bool)string{
 if s==""||s==v5.ValueNoRecord||s==v5.ValueNotKnown{return ""}
 s=strings.TrimSuffix(strings.ToLower(s),".")
 if len(s)==0||len(s)>253{return ""}
 for _,label:=range strings.Split(s,"."){
  if len(label)==0||len(label)>63||label[0]=='-'||label[len(label)-1]=='-'{return ""}
  for i:=0;i<len(label);i++{c:=label[i];if !(c>='a'&&c<='z'||c>='0'&&c<='9'||c=='-'||dns&&c=='_'){return ""}}
 }
 return s
}
func addr(s string)netip.Addr{
 a,e:=netip.ParseAddr(s);if e!=nil||a.Zone()!=""{return netip.Addr{}}
 return a
}
func(a *Aggregator) add(k Key,ns int64)error{
 r,ok:=a.rows[k]
 if !ok{
  if len(a.rows)>=a.maxKeys{return errors.New("projection aggregate capacity exceeded; original retained for retry")}
  r=Row{Key:k,FirstNS:ns,LastNS:ns}
 }
 r.Count++
 if ns<r.FirstNS{r.FirstNS=ns}
 if ns>r.LastNS{r.LastNS=ns}
 a.rows[k]=r
 return nil
}
func(a *Aggregator) line(line []byte)error{
 if e:=a.ctx.Err();e!=nil{return e}
 if len(line)>0&&line[len(line)-1]=='\r'{line=line[:len(line)-1]}
 if len(line)==0||len(line)>sensoringest.MaxRecordBytes||a.records>=a.expected{return errors.New("invalid projection record boundary")}
 a.records++
 // These streams were already independently schema-verified at archive
 // admission. Readback verifies exact bytes/count; v1 extracts none.
 if a.stream!=sensoringest.Observations{return nil}
 var ns int64
 var iface string
 var ifindex,vlan int
 var ip *v5.Network
 var tls *v5.TLS
 var dns *v5.DNS
 if a.version=="6"{
  r,e:=v6.DecodeResolved(line,a.sensor);if e!=nil{return e}
  ns,iface,ifindex,vlan=r.TimestampNS,r.Interface,r.InterfaceIndex,r.Context.VLANID
  ip,tls,dns=r.Network,r.TLS,r.DNS
 }else{
  var r v5.Observation
  if e:=json.Unmarshal(line,&r);e!=nil{return e}
  if r.SchemaVersion!="5"||r.SensorID!=a.sensor||r.ObservedAt.IsZero(){return errors.New("v5 identity or timestamp mismatch")}
  ns=r.ObservedAt.UnixNano()
  if !time.Unix(0,ns).Equal(r.ObservedAt){return errors.New("timestamp outside nanosecond range")}
  iface,ifindex,vlan=r.Observed.Interface,r.Observed.InterfaceIndex,r.Context.VLANID
  ip,tls,dns=&r.Observed.Network,&r.Observed.TLS,&r.Observed.DNS
 }
 if len(iface)>128||strings.IndexByte(iface,0)>=0||ifindex<0||ifindex>2147483647||vlan<0||vlan>4095{return errors.New("invalid observation vantage scope")}
 base:=Key{Sensor:a.sensor,Interface:iface,InterfaceIndex:ifindex,VLAN:vlan,Hour:utcHour(ns)}
 if tls!=nil&&tls.ClientHelloObserved&&ip!=nil{
  n,p:=name(tls.SNI,false),addr(ip.DestinationIP)
  if n!=""&&p.IsValid(){k:=base;k.Kind,k.Name,k.IP=SNI,n,p.String();if e:=a.add(k,ns);e!=nil{return e}}
 }
 if dns!=nil&&strings.EqualFold(dns.MessageType,"response"){
  // Count each distinct owner/type/address at most once per observation.
  // Never join query names, response_addresses, authority or additional
  // records to an answer, and never infer a connection from DNS.
  var seen map[Key]struct{}
  if len(dns.Answers)>1{seen=make(map[Key]struct{},len(dns.Answers))}
  for _,rr:=range dns.Answers{
   if !strings.EqualFold(rr.Class,"IN"){continue}
   n,p:=name(rr.Name,true),addr(rr.Value)
   if n==""||!p.IsValid(){continue}
   k:=base;k.Name,k.IP=n,p.String()
   switch strings.ToUpper(rr.Type){
   case "A":if !p.Is4(){continue};k.Kind=DNSA
   case "AAAA":if !p.Is6(){continue};k.Kind=DNSAAAA
   default:continue
   }
   if seen!=nil{if _,ok:=seen[k];ok{continue};seen[k]=struct{}{}}
   if e:=a.add(k,ns);e!=nil{return e}
  }
 }
 return nil
}
func(a *Aggregator) Write(p []byte)(int,error){
 if a==nil||a.finished{return 0,errors.New("projection closed")}
 if a.failed!=nil{return 0,a.failed}
 for rest:=p;len(rest)>0;{
  line,next,found:=bytes.Cut(rest,[]byte{'\n'})
  if len(line)>sensoringest.MaxRecordBytes+1-len(a.tail){a.failed=errors.New("projection record too large");return 0,a.failed}
  if !found{a.tail=append(a.tail,line...);break}
  if len(a.tail)>0{a.tail=append(a.tail,line...);line=a.tail}
  if e:=a.line(line);e!=nil{a.failed=fmt.Errorf("projection record %d: %w",a.records,e);return 0,a.failed}
  a.tail=a.tail[:0];rest=next
 }
 return len(p),nil
}
// Finish does not attest custody. Call only after exact source Read succeeds.
func(a *Aggregator) Finish()(Result,error){
 if a==nil||a.finished{return Result{},errors.New("projection closed")}
 a.finished=true
 if a.failed!=nil{return Result{},a.failed}
 if e:=a.ctx.Err();e!=nil{return Result{},e}
 if len(a.tail)!=0||a.records!=a.expected{return Result{},errors.New("incomplete projection")}
 out:=Result{Records:a.records,Coverage:"supported",Rows:make([]Row,0,len(a.rows))}
 if a.stream!=sensoringest.Observations{out.Coverage="unsupported_stream"}
 for _,r:=range a.rows{out.Rows=append(out.Rows,r)}
 a.rows=nil
 sort.Slice(out.Rows,func(i,j int)bool{
  x,y:=out.Rows[i].Key,out.Rows[j].Key
  if x.Sensor!=y.Sensor{return x.Sensor<y.Sensor}
  if x.Interface!=y.Interface{return x.Interface<y.Interface}
  if x.InterfaceIndex!=y.InterfaceIndex{return x.InterfaceIndex<y.InterfaceIndex}
  if x.VLAN!=y.VLAN{return x.VLAN<y.VLAN}
  if x.Kind!=y.Kind{return x.Kind<y.Kind}
  if x.Name!=y.Name{return x.Name<y.Name}
  if x.IP!=y.IP{return x.IP<y.IP}
  return x.Hour<y.Hour
 })
 return out,nil
}
