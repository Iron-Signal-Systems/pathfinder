package sensorsor
import "fmt"
// The historical catalog remains unchanged. New relational admission must
// explicitly select the new roster; unsupported streams fail closed.
var relationalExtras = map[string][]string{
 "sensor_observation":relationalObservationColumns,
 "sensor_dns_question":{},
 "sensor_dns_record":{},
 "sensor_conntrack_event":{"unreplied","original_protocol_number","original_icmp_id","original_icmp_type","original_icmp_code","reply_protocol_number","reply_icmp_id","reply_icmp_type","reply_icmp_code","source_text_state"},
 "sensor_identity_snapshot":{"endpoints_null"},
 "sensor_identity_endpoint":{"source_text_state","lease_expires_nanosecond"},
}
var relationalChildren = map[string][]string{
 "sensor_enrichment_name":{"observation_at","observation_id","name_side","name_ordinal","name_observed_at","name_observed_nanosecond","name_source","name_value"},
}
func relationalRawColumn(s string)bool{return s=="raw_record"||s=="raw_endpoint"}
func relationalCells(table string,row []any)([]string,[]any,error){
 if names,ok:=relationalChildren[table];ok{return names,row,nil}
 extras,ok:=relationalExtras[table]
 if !ok{return nil,nil,fmt.Errorf("relational projection not implemented for %s",table)}
 legacy:=Schema[table]
 if len(row)!=len(legacy)+len(extras){return nil,nil,fmt.Errorf("relational %s invalid row width %d",table,len(row))}
 names:=make([]string,0,len(row))
 cells:=make([]any,0,len(row))
 for i,name:=range legacy{
  if relationalRawColumn(name){continue}
  names=append(names,name);cells=append(cells,row[i])
 }
 return append(names,extras...),append(cells,row[len(legacy):]...),nil
}

// Two bits per nullable typed address/time source distinguish sentinel
// spellings and literal empty strings from present values.
func relationalTextState(values ...string)int64{
 var state int64
 for i,s:=range values{var n int64;switch s{case "":n=1;case "not_known":n=2;case "no_record":n=3};state|=n<<uint(2*i)}
 return state
}
