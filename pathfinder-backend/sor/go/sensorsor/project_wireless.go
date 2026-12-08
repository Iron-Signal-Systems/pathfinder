package sensorsor

import(
 "encoding/hex"
 "errors"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wireless"
)
var wirelessColumns=map[string][]string{
 "sensor_wifi_bss":{"record_id","sensor_id","batch_id","record_ordinal","segment_record_ordinal","observed_at","observed_at_ns","boot_id","acquisition_id","source","interface_name","interface_index","bssid","frequency_mhz","tsf_us","beacon_interval_tu","capability","signal_mbm","signal_unspecified","status","seen_ms_ago","last_seen_boot_ns","channel_width","probe_response_data","raw_bss","ie_raw","ie_state","ie_ids","ie_values","beacon_raw","beacon_state","beacon_ids","beacon_values","stream"},
 "sensor_bluetooth_discovery":{"record_id","sensor_id","batch_id","record_ordinal","segment_record_ordinal","observed_at","observed_at_ns","boot_id","acquisition_id","source","controller_index","timestamp_source","address","address_type","transport","rssi_raw","rssi_dbm","flags","eir","element_state","element_types","element_values","stream"},
}
func WirelessColumns()map[string][]string{
 out:=make(map[string][]string,len(wirelessColumns));for k,v:=range wirelessColumns{out[k]=append([]string(nil),v...)};return out
}
func WirelessBase(stream string)string{switch stream{case "wifi":return "sensor_wifi_bss";case "bluetooth":return "sensor_bluetooth_discovery"};return ""}
func radioBytes(h string)[]byte{b,_:=hex.DecodeString(h);if b==nil{return []byte{}};return b}
func radioNumber[T ~uint8|~uint16|~uint32|~uint64|~int8|~int32](v *T)any{
 if v==nil{return nil}
 switch n:=any(*v).(type){case uint64:return n;default:return int64(*v)}
}
func radioIE(e *wireless.WiFiElements)[]any{
 if e==nil{return []any{nil,nil,nil,nil}}
 ids:=make([]int32,len(e.Values));values:=make([][]byte,len(e.Values))
 for i,v:=range e.Values{ids[i]=int32(v.ID);values[i]=radioBytes(v.ValueHex)}
 return []any{radioBytes(e.RawHex),e.State,ids,values}
}
// AppendWirelessNative maps every field to typed columns; raw radio bytes
// are source evidence, not a serialized record or JSON fallback.
func(e *Evidence)AppendWirelessNative(stream string,ctx Context,segmentOrdinal int64,raw []byte,expectedSensor string)error{
 if !e.IsNative()||!e.IsRelational()||segmentOrdinal<1||ctx.StartOrdinal+e.Count<1||expectedSensor==""{return errors.New("invalid wireless projection context")}
 base:=WirelessBase(stream);if base==""{return errors.New("unknown wireless stream")}
 var at time.Time
 var boot,acquisition,source string
 var cells []any
 switch stream{
 case "wifi":
  r,err:=wireless.DecodeWiFi(raw);if err!=nil{return err};if r.SensorID!=expectedSensor{return errors.New("wireless sensor mismatch")}
  v:=r.Evidence;at=v.ReadAt;boot=r.BootID;acquisition=r.AcquisitionID;source=v.Source
  mac,err:=projectMAC(v.BSSID);if err!=nil{return err}
  cells=[]any{r.Interface,int64(v.InterfaceIndex),mac,radioNumber(v.FrequencyMHz),radioNumber(v.TSFUS),radioNumber(v.BeaconIntervalTU),radioNumber(v.Capability),radioNumber(v.SignalMBM),radioNumber(v.SignalUnspecified),radioNumber(v.Status),radioNumber(v.SeenMSAgo),radioNumber(v.LastSeenBootNS),radioNumber(v.ChannelWidth),v.ProbeResponseData,radioBytes(v.RawBSSHex)}
  cells=append(cells,radioIE(v.InformationElements)...);cells=append(cells,radioIE(v.BeaconElements)...)
 case "bluetooth":
  r,err:=wireless.DecodeBluetooth(raw);if err!=nil{return err};if r.SensorID!=expectedSensor{return errors.New("wireless sensor mismatch")}
  v:=r.Evidence;at=v.ObservedAt;boot=r.BootID;acquisition=r.AcquisitionID;source=v.Source
  mac,err:=projectMAC(v.Address);if err!=nil{return err}
  types:=make([]int32,len(v.Elements));values:=make([][]byte,len(v.Elements))
  for i,el:=range v.Elements{types[i]=int32(el.Type);values[i]=radioBytes(el.ValueHex)}
  cells=[]any{int64(v.Controller),v.TimestampSource,mac,int64(v.AddressType),v.Transport,int64(v.RSSIRaw),radioNumber(v.RSSIDBm),int64(v.Flags),radioBytes(v.EIRHex),v.ElementState,types,values}
 }
 ordinal:=ctx.StartOrdinal+e.Count
 row:=append([]any{sourceRecordID(ctx.BatchUUID,ordinal),ctx.SensorUUID,ctx.BatchUUID,ordinal,segmentOrdinal,at,at.UnixNano(),boot,acquisition,source},cells...)
 row=append(row,stream)
 names:=wirelessColumns[base];if len(row)!=len(names){return errors.New("wireless row width mismatch")}
 t:=e.Tables[base];if t==nil{t=&Columns{Table:base,Names:names};e.Tables[base]=t}
 t.NativeRows=append(t.NativeRows,row)
 if e.Count==0||at.Before(e.First){e.First=at};if e.Count==0||at.After(e.Last){e.Last=at};e.Count++
 return nil
}
