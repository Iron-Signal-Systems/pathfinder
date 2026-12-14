// Package wirelesssor is an isolated typed wireless relational candidate.
// No live admission or completion/proof path calls it yet.
package wirelesssor
import (
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "net"
 "strconv"
 "time"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
 "github.com/jackc/pgx/v5/pgtype"
)
const MaxRecords=4096
const MaxSourceBytes=8<<20
const MaxChildren=32768
var ErrCapacity=errors.New("wireless projection window full")
var ErrConflict=errors.New("wireless fact digest or exact typed tuple conflict")
type childSpec struct{name string; cols []string}
type family struct{prefix string; fields []string; children []childSpec}
var families=map[string]family{
"wifi":{"sensor_wifi",[]string{"bssid","transmitter","receiver","source","destination","station","ssid","observed_frequency_mhz","advertised_channel","observed_channel_width_mhz","frame_type","frame_subtype","capability_bits","status_code","listen_interval","current_ap","rsn_version","rsn_capabilities","group_cipher","group_management_cipher","pairwise_cipher_count","akm_count","ie_count"},[]childSpec{{"sensor_wifi_suite",[]string{"kind","ordinal","selector"}},{"sensor_wifi_ie",[]string{"ordinal","element_id","extension_id","declared_length","decode_state"}}}},
"bluetooth_classic":{"sensor_bt_classic",[]string{"address_kind","address_value","address_namespace","reported_name","class_of_device","page_scan_repetition_mode","clock_offset","company_identifier","connection_event","status_code","reason_code","service_count","eir_count"},[]childSpec{{"sensor_bt_classic_service",[]string{"ordinal","uuid_width","uuid_bytes"}},{"sensor_bt_classic_eir",[]string{"ordinal","ad_type","declared_length","decode_state"}}}},
"bluetooth_le":{"sensor_ble",[]string{"address_kind","address_value","address_namespace","reported_name","appearance","flags","event_bits","primary_phy","secondary_phy","advertising_sid","periodic_interval_units","data_status","connection_event","status_code","reason_code","service_count","manufacturer_count","ad_count"},[]childSpec{{"sensor_ble_service",[]string{"ordinal","uuid_width","uuid_bytes"}},{"sensor_ble_ad",[]string{"ordinal","ad_type","declared_length","decode_state"}},{"sensor_ble_manufacturer",[]string{"ordinal","company_identifier"}}}},
}
var observationCols=[]string{"cohort_day","observation_id","sensor_id","batch_id","source_ordinal","window_start_ns","window_seconds","first_ns","last_ns","report_count","capture_instance","interface_name","interface_index","radio_id","capture_method","timestamp_source","kind","decode_state","rssi_count","rssi_min","rssi_max","rssi_sum","tx_count","tx_min","tx_max","tx_sum"}
type projectedFact struct{
 digest [32]byte
 canonical []byte
 scalar []any
 children map[string][][]any
}
func (f *projectedFact)add(name string,row []any){f.children[name]=append(f.children[name],row)}
func hexBytes(s string)[]byte{v,e:=hex.DecodeString(s);if e!=nil{panic("validated hex")};if v==nil{return []byte{}};return v}
func hexPtr(s *string)any{if s==nil{return nil};return hexBytes(*s)}
func mac(s *string)any{if s==nil{return nil};v,e:=net.ParseMAC(*s);if e!=nil{panic("validated MAC")};return v}
func value[T any](v *T)any{if v==nil{return nil};return *v}
func num[T ~uint8|~uint16|~uint32](v *T)any{if v==nil{return nil};return int32(*v)}
func listCount[T any](v []T)any{if v==nil{return nil};return int32(len(v))}
func addressKind(a *w.Address)any{if a==nil{return nil};return a.Kind}
func addressValue(a *w.Address)any{if a==nil{return nil};return hexPtr(a.ValueHex)}
func addressNamespace(a *w.Address)any{if a==nil{return nil};return value(a.Namespace)}
func measurement(m *w.Measurement)[]any{if m==nil{return []any{nil,nil,nil,nil}};return []any{m.Count,m.MinimumDBM,m.MaximumDBM,m.SumDBM}}
func project[T w.Facts](facts T)(projectedFact,error){
 raw,e:=json.Marshal(facts);if e!=nil{return projectedFact{},e}
 digest:=sha256.New();digest.Write([]byte("pathfinder-wireless-fact-v1\x00"+w.Stream[T]()+"\x00"));digest.Write(raw)
 out:=projectedFact{canonical:raw}
 copy(out.digest[:],digest.Sum(nil))
 typed,e:=projectTyped(facts);if e!=nil{return projectedFact{},e}
 out.scalar=typed.scalar;out.children=typed.children
 return out,nil
}

// projectTyped is the same typed field conversion without serialization,
// hashing or dictionary resolution; A staging uses it directly.
func projectTyped[T w.Facts](facts T)(projectedFact,error){
 out:=projectedFact{children:make(map[string][][]any)}
 switch f:=any(facts).(type){
 case w.WiFiFacts:
 out.scalar=[]any{mac(f.BSSID),mac(f.Transmitter),mac(f.Receiver),mac(f.Source),mac(f.Destination),mac(f.Station),hexPtr(f.SSIDHex),value(f.ObservedFrequencyMHz),num(f.AdvertisedChannel),value(f.ObservedChannelWidthMHz),num(f.FrameType),num(f.Subtype),num(f.CapabilityBits),num(f.StatusCode),num(f.ListenInterval),mac(f.CurrentAP),num(f.RSNVersion),num(f.RSNCapabilities),hexPtr(f.GroupCipherHex),hexPtr(f.GroupManagementCipherHex),listCount(f.PairwiseCiphers),listCount(f.AKMSuites),listCount(f.IEDescriptors)}
 for i,x:=range f.PairwiseCiphers{out.add("sensor_wifi_suite",[]any{"pairwise",int32(i),hexBytes(x)})}
for i,x:=range f.AKMSuites{out.add("sensor_wifi_suite",[]any{"akm",int32(i),hexBytes(x)})}
for i,x:=range f.IEDescriptors{out.add("sensor_wifi_ie",[]any{int32(i),int32(x.ElementID),num(x.ExtensionID),int32(x.DeclaredLength),x.DecodeState})}
case w.ClassicFacts:
 out.scalar=[]any{addressKind(f.Address),addressValue(f.Address),addressNamespace(f.Address),hexPtr(f.NameHex),num(f.ClassOfDevice),num(f.PageScanRepetitionMode),num(f.ClockOffset),num(f.CompanyIdentifier),value(f.ConnectionEvent),num(f.StatusCode),num(f.ReasonCode),listCount(f.Services),listCount(f.EIRDescriptors)}
 for i,x:=range f.Services{out.add("sensor_bt_classic_service",[]any{int32(i),int32(x.Width),hexBytes(x.BytesHex)})}
for i,x:=range f.EIRDescriptors{out.add("sensor_bt_classic_eir",[]any{int32(i),int32(x.ADType),int32(x.DeclaredLength),x.DecodeState})}
case w.LEFacts:
 out.scalar=[]any{addressKind(f.Address),addressValue(f.Address),addressNamespace(f.Address),hexPtr(f.NameHex),num(f.Appearance),num(f.Flags),num(f.EventBits),num(f.PrimaryPHY),num(f.SecondaryPHY),num(f.AdvertisingSID),num(f.PeriodicIntervalUnits),num(f.DataStatus),value(f.ConnectionEvent),num(f.StatusCode),num(f.ReasonCode),listCount(f.Services),listCount(f.ManufacturerIDs),listCount(f.ADDescriptors)}
 for i,x:=range f.Services{out.add("sensor_ble_service",[]any{int32(i),int32(x.Width),hexBytes(x.BytesHex)})}
for i,x:=range f.ADDescriptors{out.add("sensor_ble_ad",[]any{int32(i),int32(x.ADType),int32(x.DeclaredLength),x.DecodeState})}
for i,x:=range f.ManufacturerIDs{out.add("sensor_ble_manufacturer",[]any{int32(i),int32(x)})}
 default:return projectedFact{},errors.New("unsupported facts")
 }
 return out,nil
}
func uuid(s string)(pgtype.UUID,error){var u pgtype.UUID;e:=u.Scan(s);if e!=nil||!u.Valid{return u,errors.New("invalid registered UUID")};return u,nil}
func sourceID(batch string,n int64)pgtype.UUID{
 d:=sha256.Sum256([]byte("sensor-source-record-v1\x00"+batch+"\x00"+strconv.FormatInt(n,10)))
 d[6]=d[6]&15|64;d[8]=d[8]&63|128
 var u pgtype.UUID;copy(u.Bytes[:],d[:16]);u.Valid=true;return u
}
// Window owns at most one bounded source slice of one original. Caller
// retains transaction/original authority and must discard on any error
// other than capacity (flush then retry same ordinal).
type Window[T w.Facts] struct{
 sensor,batch pgtype.UUID
 batchText,sensorKey string
 next int64
 bytes,children int
 facts map[[32]byte]*projectedFact
 rows [][]any
}
func NewWindow[T w.Facts](sensorUUID,batchUUID,sensorKey string,first int64)(*Window[T],error){
 s,e:=uuid(sensorUUID);if e!=nil{return nil,e};b,e:=uuid(batchUUID);if e!=nil{return nil,e}
 if first<1||first>1_000_000||sensorKey==""||b.String()!=batchUUID||s.String()!=sensorUUID{return nil,errors.New("invalid source window identity")}
 return &Window[T]{sensor:s,batch:b,batchText:batchUUID,sensorKey:sensorKey,next:first,facts:make(map[[32]byte]*projectedFact)},nil
}
func (a *Window[T]) Len()int{return len(a.rows)}
func (a *Window[T]) DistinctFacts()int{return len(a.facts)}
func (a *Window[T]) Append(ordinal int64,raw []byte)error{
 if ordinal!=a.next||ordinal>1_000_000{return errors.New("wireless source ordinal discontinuity")}
 if len(a.rows)>=MaxRecords||len(raw)+1>MaxSourceBytes-a.bytes{return ErrCapacity}
 r,e:=w.Decode[T](raw,a.sensorKey);if e!=nil{return e}
 f,e:=project(r.Facts);if e!=nil{return e}
 if old:=a.facts[f.digest];old!=nil{
  if string(old.canonical)!=string(f.canonical){return ErrConflict}
 }else{
  n:=0;for _,rows:=range f.children{n+=len(rows)}
  if n>MaxChildren-a.children{return ErrCapacity}
  a.children+=n;a.facts[f.digest]=&f
 }
 at:=time.Unix(0,r.WindowStartNS).UTC()
 day:=time.Date(at.Year(),at.Month(),at.Day(),0,0,0,0,time.UTC)
 row:=[]any{day,sourceID(a.batchText,ordinal),a.sensor,a.batch,ordinal,r.WindowStartNS,r.WindowSeconds,r.FirstNS,r.LastNS,r.Count,r.CaptureInstance,r.InterfaceName,value(r.InterfaceIndex),value(r.RadioID),r.CaptureMethod,r.TimestampSource,r.Kind,r.DecodeState}
 row=append(row,measurement(r.RSSI)...);row=append(row,measurement(r.TxPower)...)
 row=append(row,f.digest[:])
 a.rows=append(a.rows,row);a.bytes+=len(raw)+1;a.next++
 return nil
}
