package capture

import (
 "errors"
 "net"
 "net/netip"
 "strings"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
)

// UploadTuple is an exact sender-owned TCP connection on an interface.
// This is a matcher contract, not a source of connection ownership.
// Only a trusted sender registration boundary may supply these tuples.
type UploadTuple struct{
 Interface string
 InterfaceIndex int
 LocalMAC string
 Local netip.AddrPort
 Remote netip.AddrPort
}

func (t UploadTuple) validate()(UploadTuple,error){
 mac,err:=net.ParseMAC(t.LocalMAC)
 if t.Interface==""||t.InterfaceIndex<=0||err!=nil||len(mac)!=6||mac[0]&1!=0||mac.String()=="00:00:00:00:00:00"{
  return t,errors.New("invalid upload interface identity")
 }
 l,r:=t.Local.Addr(),t.Remote.Addr()
 if !l.IsGlobalUnicast()||!r.IsGlobalUnicast()||l.Is4In6()||r.Is4In6()||l.Zone()!=""||r.Zone()!=""||l.BitLen()!=r.BitLen()||l==r||t.Local.Port()==0||t.Remote.Port()==0{
  return t,errors.New("invalid exact upload endpoint")
 }
 t.LocalMAC=mac.String()
 return t,nil
}

// UploadMatcher is an immutable bounded snapshot. No allocation or lock
// is needed on the per-frame path; replace snapshots outside capture.
type UploadMatcher struct{
 byInterface map[int][]UploadTuple
}
func CompileUploadTuples(tuples []UploadTuple)(UploadMatcher,error){
 if len(tuples)>256{return UploadMatcher{},errors.New("too many upload tuples")}
 out:=UploadMatcher{byInterface:make(map[int][]UploadTuple)}
 seen:=make(map[UploadTuple]bool)
 for _,t:=range tuples{
  t,err:=t.validate();if err!=nil{return UploadMatcher{},err}
  if seen[t]{return UploadMatcher{},errors.New("duplicate upload tuple")}
  seen[t]=true
  out.byInterface[t.InterfaceIndex]=append(out.byInterface[t.InterfaceIndex],t)
 }
 return out,nil
}

// Matches excludes only exact bidirectional TCP endpoints and local MAC
// on the registered interface. Fragments and incomplete evidence survive.
func (m UploadMatcher) Matches(iface string,index int,e observation.Ethernet,n *observation.Network,src,dst uint16)bool{
 if n==nil||n.Protocol!="tcp"||n.Fragmented||src==0||dst==0{return false}
 tuples:=m.byInterface[index];if len(tuples)==0{return false}
 source,err:=netip.ParseAddr(n.SourceIP);if err!=nil{return false}
 destination,err:=netip.ParseAddr(n.DestinationIP);if err!=nil{return false}
 a,b:=netip.AddrPortFrom(source,src),netip.AddrPortFrom(destination,dst)
 for _,t:=range tuples{
  if t.Interface!=iface{continue}
  if (a==t.Local&&b==t.Remote&&strings.EqualFold(e.SourceMAC,t.LocalMAC))||
     (b==t.Local&&a==t.Remote&&strings.EqualFold(e.DestinationMAC,t.LocalMAC)){return true}
 }
 return false
}
