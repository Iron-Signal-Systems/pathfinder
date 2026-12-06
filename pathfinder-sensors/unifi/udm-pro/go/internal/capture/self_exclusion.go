package capture

import (
    "fmt"
    "net"
    "net/netip"
    "strings"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
)

// SelfExclusion matches an explicitly configured local TCP endpoint, in
// either direction. Rules never remove non-TCP or fragmented evidence.
type SelfExclusion struct {
    Interface string `json:"interface"`
    LocalMAC string `json:"local_mac"`
    LocalIP string `json:"local_ip"`
    LocalPort uint16 `json:"local_port,omitempty"`
    RemoteIP string `json:"remote_ip,omitempty"`
    RemotePort uint16 `json:"remote_port,omitempty"`
}

func CompileSelfExclusions(rules []SelfExclusion, interfaces []string) ([]SelfExclusion, error) {
    if len(rules)>64 { return nil, fmt.Errorf("too many self-exclusion rules") }
    out := make([]SelfExclusion, 0, len(rules))
    seen := map[SelfExclusion]bool{}
    for i, r := range rules {
        valid := false
        for _, name := range interfaces { if name==r.Interface { valid=true; break } }
        mac, me := net.ParseMAC(r.LocalMAC)
        addr, ae := netip.ParseAddr(r.LocalIP)
        if !valid || me!=nil || len(mac)!=6 || mac[0]&1!=0 || mac.String()=="00:00:00:00:00:00" || ae!=nil || !addr.IsGlobalUnicast() || addr.Zone()!="" || addr.Is4In6() || (r.LocalPort==0)==(r.RemotePort==0) || (r.RemotePort!=0 && r.RemoteIP=="") {
            return nil, fmt.Errorf("invalid self-exclusion rule %d", i+1)
        }
        r.LocalMAC, r.LocalIP = mac.String(), addr.String()
        if r.RemoteIP!="" {
            peer, err := netip.ParseAddr(r.RemoteIP)
            if err!=nil || !peer.IsGlobalUnicast() || peer.Zone()!="" || peer.Is4In6() || peer.BitLen()!=addr.BitLen() || peer==addr { return nil, fmt.Errorf("invalid self-exclusion peer in rule %d",i+1) }
            r.RemoteIP=peer.String()
        }
        if seen[r] { return nil, fmt.Errorf("duplicate self-exclusion rule %d",i+1) }
        seen[r]=true
        out=append(out,r)
    }
    return out,nil
}

func excludedTCP(rules []SelfExclusion, iface string, e observation.Ethernet, n *observation.Network, src, dst uint16) bool {
    if len(rules)==0 || n==nil || n.Protocol!="tcp" || n.Fragmented || src==0 || dst==0 { return false }
    for _, r := range rules {
        if r.Interface!=iface { continue }
        if selfEndpoint(r,e.SourceMAC,n.SourceIP,n.DestinationIP,src,dst) ||
           selfEndpoint(r,e.DestinationMAC,n.DestinationIP,n.SourceIP,dst,src) { return true }
    }
    return false
}
func selfEndpoint(r SelfExclusion, mac, local, remote string, lp,rp uint16) bool {
    return strings.EqualFold(mac,r.LocalMAC) && local==r.LocalIP &&
        (r.RemoteIP=="" || remote==r.RemoteIP) &&
        (r.LocalPort==0 || r.LocalPort==lp) && (r.RemotePort==0 || r.RemotePort==rp)
}
