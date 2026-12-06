package observationv6

import(
 "bytes"
 "encoding/json"
 "errors"
 "fmt"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
)

// DecodeCanonical is the strict offline wire proof boundary. It rejects
// unknown, duplicate, missing, null-substituted, reordered or noncanonical
// fields instead of accepting encoding/json's normalization as evidence.
// Whitespace outside string values is permitted. The restored V5 record
// is an equivalence oracle, not a native backend projection fast path.
// No transport identity authentication is performed here.
func DecodeCanonical(raw []byte,expectedSensorID string)(Record,v5.Observation,error){
 r,err:=decodeWire(raw,expectedSensorID)
 if err!=nil{return Record{},v5.Observation{},err}
 restored,err:=ToV5(r);if err!=nil{return Record{},v5.Observation{},err}
 return r,restored,nil
}
// Native consumers use the direct compact decoder, with the historical
// strict implementation as fallback. The independent offline oracle stays unchanged.
func decodeNativeWire(raw []byte,expectedSensorID string)(Record,error){
 if len(raw)>0&&len(raw)<=MaxArchiveRecordBytes{
  if r,ok:=decodePlainWire(raw);ok{
   if r.SchemaVersion!=Version||r.SensorID==""||r.SensorID==v5.ValueNotKnown||r.SensorID==v5.ValueNoRecord||(expectedSensorID!=""&&r.SensorID!=expectedSensorID){return Record{},errors.New("v6 invalid wire identity or version")}
   return r,nil
  }
 }
 return decodeWire(raw,expectedSensorID)
}
func decodeWire(raw []byte,expectedSensorID string)(Record,error){
 var r Record
 if len(raw)==0||len(raw)>MaxArchiveRecordBytes{return r,errors.New("v6 invalid wire record size")}
 if err:=json.Unmarshal(raw,&r);err!=nil{return Record{},fmt.Errorf("v6 wire decode: %w",err)}
 if r.SchemaVersion!=Version{return Record{},errors.New("v6 unsupported schema")}
 if r.SensorID==""||r.SensorID==v5.ValueNotKnown||r.SensorID==v5.ValueNoRecord{return Record{},errors.New("v6 invalid sensor identity")}
 if expectedSensorID!=""&&r.SensorID!=expectedSensorID{return Record{},errors.New("v6 sensor identity mismatch")}
 canonical,err:=json.Marshal(r);if err!=nil{return Record{},err}
 // The managed encoder emits compact canonical bytes. Avoid allocating
 // and scanning another full copy on that common path. Whitespace-only
 // variants still take the original strict comparison path.
 if bytes.Equal(raw,canonical){return r,nil}
 var compact bytes.Buffer
 if err=json.Compact(&compact,raw);err!=nil||!bytes.Equal(compact.Bytes(),canonical){return Record{},errors.New("v6 noncanonical complete wire record")}
 return r,nil
}
