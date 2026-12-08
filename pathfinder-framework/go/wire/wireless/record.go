// Package wireless defines candidate wireless evidence, separate from Ethernet
// observations. Wire validation alone does not authorize transport admission.
package wireless

import (
 "bytes"
 "encoding/hex"
 "encoding/json"
 "errors"
 "net"
 "regexp"
 "time"
)

const Version="1"
const WiFiStream="wifi"
const BluetoothStream="bluetooth"
const MaxRecordBytes=4<<20
var identity=regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)
var ErrInvalid=errors.New("invalid wireless evidence record")

type WiFiElement struct{
 ID uint8 `json:"id"`
 ValueHex string `json:"value_hex"`
}
type WiFiElements struct{
 RawHex string `json:"raw_hex"`
 State string `json:"state"`
 Values []WiFiElement `json:"values"`
}

// WiFiBSS describes an OS cache entry, not proof of a fresh RF sighting.
type WiFiBSS struct{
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
 InformationElements *WiFiElements `json:"information_elements"`
 BeaconElements *WiFiElements `json:"beacon_elements"`
 RawBSSHex string `json:"raw_bss_hex"`
}
type BluetoothElement struct{
 Type uint8 `json:"type"`
 ValueHex string `json:"value_hex"`
}
// BluetoothDiscovery is a native management event. The controller may
// merge advertising and scan-response data; no physical-device inference.
type BluetoothDiscovery struct{
 Controller uint16 `json:"controller_index"`
 ObservedAt time.Time `json:"observed_at"`
 TimestampSource string `json:"timestamp_source"`
 Source string `json:"source"`
 Address string `json:"address"`
 AddressType uint8 `json:"address_type"`
 Transport string `json:"transport"`
 RSSIRaw int8 `json:"rssi_raw"`
 RSSIDBm *int8 `json:"rssi_dbm"`
 Flags uint32 `json:"flags"`
 EIRHex string `json:"eir_hex"`
 Elements []BluetoothElement `json:"elements"`
 ElementState string `json:"element_state"`
}

// Each acquisition is retained as a separate record, not an inventory upsert.
// A cycle identifier associates BSS entries with their acquisition cycle;
// an incomplete dump may still contain valid individual observations.
type WiFiRecord struct{
 SchemaVersion string `json:"schema_version"`
 RecordType string `json:"record_type"`
 SensorID string `json:"sensor_id"`
 BootID string `json:"boot_id"`
 AcquisitionID string `json:"acquisition_id"`
 Interface string `json:"interface"`
 Evidence WiFiBSS `json:"evidence"`
}
type BluetoothRecord struct{
 SchemaVersion string `json:"schema_version"`
 RecordType string `json:"record_type"`
 SensorID string `json:"sensor_id"`
 BootID string `json:"boot_id"`
 AcquisitionID string `json:"acquisition_id"`
 Evidence BluetoothDiscovery `json:"evidence"`
}

func validHeader(version,kind,want,sensor,boot,acquisition string)bool{
 return version==Version&&kind==want&&identity.MatchString(sensor)&&sensor!="no_record"&&sensor!="not_known"&&identity.MatchString(boot)&&identity.MatchString(acquisition)
}
func validTime(t time.Time)bool{return !t.IsZero()&&t.Location()==time.UTC&&t.Year()>=1970&&t.Before(time.Unix(0,1<<63-1).UTC())}
func validMAC(s string)bool{m,e:=net.ParseMAC(s);return e==nil&&len(m)==6&&m.String()==s}
func rawHex(s string,max int)([]byte,error){
 if len(s)>max*2||len(s)%2!=0{return nil,ErrInvalid}
 b,e:=hex.DecodeString(s)
 if e!=nil||hex.EncodeToString(b)!=s{return nil,ErrInvalid}
 return b,nil
}
func validWiFiElements(e *WiFiElements)bool{
 if e==nil{return true}
 b,err:=rawHex(e.RawHex,65535);if err!=nil||e.Values==nil{return false}
 pos:=0;state:="complete"
 for len(b)>0{
  if len(b)<2||int(b[1])>len(b)-2{state="malformed";break}
  n:=int(b[1])+2
  if pos>=len(e.Values)||e.Values[pos].ID!=b[0]||e.Values[pos].ValueHex!=hex.EncodeToString(b[2:n]){return false}
  pos++;b=b[n:]
 }
 return pos==len(e.Values)&&state==e.State
}
func validBluetoothElements(e BluetoothDiscovery)bool{
 b,err:=rawHex(e.EIRHex,65521);if err!=nil||e.Elements==nil{return false}
 pos:=0;state:="complete"
 for len(b)>0{
  n:=int(b[0]);b=b[1:]
  if n==0{for _,v:=range b{if v!=0{state="malformed";break}};break}
  if n>len(b){state="malformed";break}
  if pos>=len(e.Elements)||e.Elements[pos].Type!=b[0]||e.Elements[pos].ValueHex!=hex.EncodeToString(b[1:n]){return false}
  pos++;b=b[n:]
 }
 return pos==len(e.Elements)&&state==e.ElementState
}
func(r WiFiRecord)Validate()error{
 e:=r.Evidence
 if !validHeader(r.SchemaVersion,r.RecordType,"wifi_bss_cache",r.SensorID,r.BootID,r.AcquisitionID)||
 !identity.MatchString(r.Interface)||e.InterfaceIndex==0||!validTime(e.ReadAt)||e.Source!="nl80211_bss_cache"||!validMAC(e.BSSID)||
 !validWiFiElements(e.InformationElements)||!validWiFiElements(e.BeaconElements){return ErrInvalid}
 b,err:=rawHex(e.RawBSSHex,65535)
 if err!=nil||len(b)==0{return ErrInvalid}
 return nil
}
func(r BluetoothRecord)Validate()error{
 e:=r.Evidence
 if !validHeader(r.SchemaVersion,r.RecordType,"bluetooth_discovery",r.SensorID,r.BootID,r.AcquisitionID)||
 e.Controller==65535||!validTime(e.ObservedAt)||e.TimestampSource!="userspace_receive"||e.Source!="linux_mgmt_device_found"||!validMAC(e.Address)||!validBluetoothElements(e){return ErrInvalid}
 transport:="unknown";switch e.AddressType{case 0:transport="bredr";case 1,2:transport="le"}
 if e.Transport!=transport{return ErrInvalid}
 if e.RSSIRaw==127 {if e.RSSIDBm!=nil{return ErrInvalid}} else if e.RSSIDBm==nil||*e.RSSIDBm!=e.RSSIRaw{return ErrInvalid}
 return nil
}
func appendRecord(dst []byte,r interface{Validate()error})([]byte,error){
 if err:=r.Validate();err!=nil{return dst,err}
 b,err:=json.Marshal(r);if err!=nil{return dst,err}
 if len(b)>MaxRecordBytes{return dst,ErrInvalid}
 return append(dst,b...),nil
}
func AppendWiFi(dst []byte,r WiFiRecord)([]byte,error){return appendRecord(dst,r)}
func AppendBluetooth(dst []byte,r BluetoothRecord)([]byte,error){return appendRecord(dst,r)}

// Decode requires canonical bytes: missing, duplicate, unknown and
// noncanonical fields are rejected. Callers verify custody separately.
func DecodeWiFi(b []byte)(WiFiRecord,error){
 var r WiFiRecord
 if len(b)==0||len(b)>MaxRecordBytes{return r,ErrInvalid}
 if err:=json.Unmarshal(b,&r);err!=nil{return r,err}
 canonical,err:=AppendWiFi(nil,r);if err!=nil||!bytes.Equal(b,canonical){return WiFiRecord{},ErrInvalid}
 return r,nil
}
func DecodeBluetooth(b []byte)(BluetoothRecord,error){
 var r BluetoothRecord
 if len(b)==0||len(b)>MaxRecordBytes{return r,ErrInvalid}
 if err:=json.Unmarshal(b,&r);err!=nil{return r,err}
 canonical,err:=AppendBluetooth(nil,r);if err!=nil||!bytes.Equal(b,canonical){return BluetoothRecord{},ErrInvalid}
 return r,nil
}
