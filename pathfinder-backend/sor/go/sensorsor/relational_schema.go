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
 "sensor_health":{"capture_started_nanosecond","capture_queue_capacity","capture_queue_high_water","capture_interfaces_null","conntrack_started_at","conntrack_started_nanosecond","conntrack_datagrams_truncated","conntrack_destroy_events","conntrack_events_written","conntrack_messages_ignored","conntrack_new_events","conntrack_parse_rejected","conntrack_receive_errors","conntrack_update_events","conntrack_write_failures","conntrack_socket_buffer_bytes","conntrack_socket_buffer_mode","conntrack_socket_buffer_requested","identity_enabled","identity_interval_seconds","identity_last_snapshot_at","identity_read_failures","identity_snapshots_written","identity_write_failures","storage_enabled","lifecycle_present"},
}
var relationalChildren = map[string][]string{
 "sensor_health_interface":{"health_id","interface_ordinal","interface_name","decode_rejected","kernel_drops","kernel_packets","kernel_statistics_status","kernel_timestamped_frames","observations_decoded","observations_queued","socket_receive_buffer_bytes","socket_receive_buffer_mode","socket_receive_buffer_requested","timestamp_control_failures","timestamp_mode","userspace_frames","userspace_timestamp_fallback_frames"},
 "sensor_health_storage":{"health_id","storage_kind","active_bytes","completed_bytes","completed_segments","compressed_segments","compression_active","compression_backlog","compression_completed","compression_failures","compression_mode","raw_completed_segments","retention_deletes"},
 "sensor_health_lifecycle":{"health_id","lifecycle_ordinal","stream","state","since_at","since_nanosecond","pressure_retries","pressure_expired"},
 "sensor_enrichment_name":{"observation_at","observation_id","name_side","name_ordinal","name_observed_at","name_observed_nanosecond","name_source","name_value"},
}
func relationalRawColumn(s string)bool{return s=="raw_record"||s=="raw_endpoint"}
func relationalCells(table string,row []any)([]string,[]any,error){
 if names,ok:=relationalChildren[table];ok{return names,row,nil}
 extras,ok:=relationalExtras[table]
 if !ok{return nil,nil,fmt.Errorf("relational projection not implemented for %s",table)}
 legacy:=Schema[table]
 if len(row)!=len(legacy)+len(extras){return nil,nil,fmt.Errorf("relational %s invalid row width %d",table,len(row))}
 // add owns this row: compact the excluded raw cell in place, rather
 // than allocating and copying a second full row for every record.
 n:=0
 for i,name:=range legacy{
  if relationalRawColumn(name){continue}
  row[n]=row[i];n++
 }
 n+=copy(row[n:],row[len(legacy):])
 clear(row[n:])
 return RelationalSchema[table],row[:n],nil
}

// Two bits per nullable typed address/time source distinguish sentinel
// spellings and literal empty strings from present values.
func relationalTextState(values ...string)int64{
 var state int64
 for i,s:=range values{var n int64;switch s{case "":n=1;case "not_known":n=2;case "no_record":n=3};state|=n<<uint(2*i)}
 return state
}

 // RelationalSchema is immutable after package initialization. The live
 // database catalog must match this explicit roster before any writes.
 var RelationalSchema=func()map[string][]string{
  m:=make(map[string][]string)
  for table,extra:=range relationalExtras{
   var names []string
   for _,name:=range Schema[table]{if !relationalRawColumn(name){names=append(names,name)}}
   m[table]=append(names,extra...)
  }
  for table,names:=range relationalChildren{m[table]=names}
  return m
 }()
