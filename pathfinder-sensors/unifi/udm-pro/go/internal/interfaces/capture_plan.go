package interfaces

import (
 "errors"
 "sort"
)

// CaptureLink is the native link-layer type, not an interface-name guess.
type CaptureLink struct {
 Interface Interface
 // Linux ARPHRD type, supplied by a native inventory adapter.
 HardwareType uint16
 HardwareTypeKnown bool
}
type CaptureDecision struct {
 Name string
 Index int
 MTU int
 HardwareType uint16
 Eligible bool
 Reason string
}

// PlanEthernetCapture classifies a snapshot for the existing Ethernet
// frame decoder. No sockets are opened and no interface is changed.
// Loopback and non-Ethernet tunnels require their own validated adapter.
func PlanEthernetCapture(links []CaptureLink)([]CaptureDecision,error){
 if len(links)>4096{return nil,errors.New("interface inventory exceeds limit")}
 names:=map[string]bool{};indexes:=map[int]bool{}
 out:=make([]CaptureDecision,0,len(links))
 for _,l:=range links{
  i:=l.Interface
  if i.Name==""||i.Index<=0||names[i.Name]||indexes[i.Index]{return nil,errors.New("invalid or duplicate interface identity")}
  names[i.Name]=true;indexes[i.Index]=true
  d:=CaptureDecision{Name:i.Name,Index:i.Index,MTU:i.MTU,HardwareType:l.HardwareType}
  switch{
  case !l.HardwareTypeKnown:d.Reason="unknown_link_type"
  case l.HardwareType==772:d.Reason="loopback_adapter_required"
  case l.HardwareType!=1:d.Reason="link_adapter_required"
  case !i.AdminUp:d.Reason="administratively_down"
  case i.MTU<=0:d.Reason="unknown_mtu"
  default:d.Eligible=true;d.Reason="ethernet"
  }
  out=append(out,d)
 }
 sort.Slice(out,func(i,j int)bool{return out[i].Index<out[j].Index})
 return out,nil
}
