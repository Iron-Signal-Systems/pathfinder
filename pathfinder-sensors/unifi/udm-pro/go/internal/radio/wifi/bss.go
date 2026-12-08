// Package wifi decodes native Linux nl80211 BSS cache evidence.
// Diagnostic model only: not yet an admitted sensor wire record.
package wifi

import (
 "encoding/binary"
 "encoding/hex"
 "errors"
 "fmt"
 "net"
 "time"
)

const (
 attrIfindex=3
 attrBSS=47
 attrMask=0x3fff
 maxAttrs=65535
)
var ErrMalformed=errors.New("malformed nl80211 attributes")

type attribute struct { rawType uint16; value []byte }

func attributes(raw []byte)([]attribute,error){
 if len(raw)>maxAttrs{return nil,ErrMalformed}
 var out []attribute
 for len(raw)>0{
  if len(raw)<4{return nil,ErrMalformed}
  n:=int(binary.LittleEndian.Uint16(raw))
  if n<4||n>len(raw){return nil,ErrMalformed}
  out=append(out,attribute{binary.LittleEndian.Uint16(raw[2:]),raw[4:n]})
  aligned:=(n+3)&^3
  if aligned>len(raw){return nil,ErrMalformed}
  raw=raw[aligned:]
 }
 return out,nil
}

type Element struct{
 ID uint8 `json:"id"`
 ValueHex string `json:"value_hex"`
}
type Elements struct {
 RawHex string `json:"raw_hex"`
 State string `json:"state"`
 Values []Element `json:"values"`
}
func decodeElements(raw []byte) *Elements{
 out:=&Elements{RawHex:hex.EncodeToString(raw),State:"complete",Values:[]Element{}}
 for len(raw)>0{
  if len(raw)<2||int(raw[1])>len(raw)-2{out.State="malformed";break}
  n:=int(raw[1])+2
  out.Values=append(out.Values,Element{raw[0],hex.EncodeToString(raw[2:n])})
  raw=raw[n:]
 }
 return out
}

// BSS is the kernel's reported cache entry, not a new RF sighting.
// SeenMSAgo and LastSeenBootNS refer to the kernel's observation;
// ReadAt is the userspace cache read time.
type BSS struct {
 InterfaceIndex uint32 `json:"interface_index"`
 ReadAt time.Time `json:"read_at"`
 Source string `json:"source"`
 BSSID string `json:"bssid"`
 FrequencyMHz *uint32 `json:"frequency_mhz"`
 TSFUS *uint64 `json:"tsf_us"`
 BeaconIntervalTU *uint16 `json:"beacon_interval_tu"`
 Capability *uint16 `json:"capability"`
 SignalMBM *int32 `json:"signal_mbm"`
 SignalUnspecified *uint8 `json:"signal_unspecified"`
 Status *uint32 `json:"status"`
 SeenMSAgo *uint32 `json:"seen_ms_ago"`
 LastSeenBootNS *uint64 `json:"last_seen_boot_ns"`
 ChannelWidth *uint32 `json:"channel_width"`
 ProbeResponseData bool `json:"probe_response_data"`
 InformationElements *Elements `json:"information_elements"`
 BeaconElements *Elements `json:"beacon_elements"`
 RawBSSHex string `json:"raw_bss_hex"`
}

func u16(v []byte)(*uint16,error){if len(v)!=2{return nil,ErrMalformed};x:=binary.LittleEndian.Uint16(v);return &x,nil}
func u32(v []byte)(*uint32,error){if len(v)!=4{return nil,ErrMalformed};x:=binary.LittleEndian.Uint32(v);return &x,nil}
func u64(v []byte)(*uint64,error){if len(v)!=8{return nil,ErrMalformed};x:=binary.LittleEndian.Uint64(v);return &x,nil}

// DecodeBSS accepts the attributes following the generic-netlink header.
// The caller must validate netlink sender, sequence and command separately.
func DecodeBSS(raw []byte,requestedIndex uint32,readAt time.Time)(*BSS,error){
 if requestedIndex==0||readAt.IsZero(){return nil,ErrMalformed}
 top,err:=attributes(raw);if err!=nil{return nil,err}
 var data []byte
 var index *uint32
 for _,a:=range top{
  switch a.rawType&attrMask{
  case attrIfindex:
   if index!=nil{return nil,ErrMalformed}
   index,err=u32(a.value);if err!=nil{return nil,err}
  case attrBSS:
   if data!=nil||len(a.value)==0{return nil,ErrMalformed};data=a.value
  }
 }
 if data==nil||index==nil||*index!=requestedIndex{return nil,ErrMalformed}
 nested,err:=attributes(data);if err!=nil{return nil,err}
 d:=&BSS{InterfaceIndex:*index,ReadAt:readAt.UTC(),Source:"nl80211_bss_cache",RawBSSHex:hex.EncodeToString(data)}
 seen:=map[uint16]bool{}
 for _,a:=range nested{
  k:=a.rawType&attrMask
  if k>=1&&k<=15&&k!=13{
   if seen[k]||a.rawType&0x4000!=0{return nil,ErrMalformed}
   seen[k]=true
  }
  switch k{
  case 1:if len(a.value)!=6{return nil,ErrMalformed};d.BSSID=net.HardwareAddr(a.value).String()
  case 2:d.FrequencyMHz,err=u32(a.value)
  case 3:d.TSFUS,err=u64(a.value)
  case 4:d.BeaconIntervalTU,err=u16(a.value)
  case 5:d.Capability,err=u16(a.value)
  case 6:d.InformationElements=decodeElements(a.value)
  case 7:var x *uint32;x,err=u32(a.value);if err==nil{v:=int32(*x);d.SignalMBM=&v}
  case 8:if len(a.value)!=1{return nil,ErrMalformed};v:=a.value[0];d.SignalUnspecified=&v
  case 9:d.Status,err=u32(a.value)
  case 10:d.SeenMSAgo,err=u32(a.value)
  case 11:d.BeaconElements=decodeElements(a.value)
  case 12:d.ChannelWidth,err=u32(a.value)
  case 14:if len(a.value)!=0{return nil,ErrMalformed};d.ProbeResponseData=true
  case 15:d.LastSeenBootNS,err=u64(a.value)
  }
  if err!=nil{return nil,fmt.Errorf("BSS attribute %d: %w",k,err)}
 }
 if d.BSSID==""{return nil,ErrMalformed}
 return d,nil
}
