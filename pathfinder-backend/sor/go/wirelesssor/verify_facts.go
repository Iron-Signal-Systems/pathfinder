package wirelesssor

import (
 "context"

 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
 "github.com/jackc/pgx/v5"
)

// This is a separately authored inverse mapping, not A's row roster.
// It preserves explicit null vs empty, all scalar values and every child.
func readWiFi(ctx context.Context,tx factReadQuery,ids []int64)(map[int64]w.WiFiFacts,error){
 m:=map[int64]*readFact[w.WiFiFacts]{}
 rows,e:=tx.Query(ctx,`SELECT fact_id,fact_sha256,bssid::text,transmitter::text,receiver::text,source::text,destination::text,station::text,encode(ssid,'hex'),observed_frequency_mhz,advertised_channel,observed_channel_width_mhz,frame_type,frame_subtype,capability_bits,status_code,listen_interval,current_ap::text,rsn_version,rsn_capabilities,encode(group_cipher,'hex'),encode(group_management_cipher,'hex'),pairwise_cipher_count,akm_count,ie_count FROM pathfinder.sensor_wifi_fact WHERE fact_id=ANY($1)`,ids)
 if e!=nil{return nil,e};defer rows.Close()
 budget:=0
 for rows.Next(){
  var id int64;f:=&readFact[w.WiFiFacts]{counts:make([]*int32,3)};x:=&f.value
  if e=rows.Scan(&id,&f.digest,&x.BSSID,&x.Transmitter,&x.Receiver,&x.Source,&x.Destination,&x.Station,&x.SSIDHex,&x.ObservedFrequencyMHz,&x.AdvertisedChannel,&x.ObservedChannelWidthMHz,&x.FrameType,&x.Subtype,&x.CapabilityBits,&x.StatusCode,&x.ListenInterval,&x.CurrentAP,&x.RSNVersion,&x.RSNCapabilities,&x.GroupCipherHex,&x.GroupManagementCipherHex,&f.counts[0],&f.counts[1],&f.counts[2]);e!=nil{return nil,e}
  if e=childBudget(&budget,f.counts);e!=nil{return nil,e}
  if x.PairwiseCiphers,e=list[string](f.counts[0]);e!=nil{return nil,e}
  if x.AKMSuites,e=list[string](f.counts[1]);e!=nil{return nil,e}
  if x.IEDescriptors,e=list[w.IEDescriptor](f.counts[2]);e!=nil{return nil,e}
  m[id]=f
 }
 if e=rows.Err();e!=nil{return nil,e};rows.Close()
 e=visit(ctx,tx,`SELECT fact_id,kind,ordinal,encode(selector,'hex') FROM pathfinder.sensor_wifi_suite WHERE fact_id=ANY($1) ORDER BY fact_id,kind,ordinal LIMIT $2`,ids,func(rows pgx.Rows)error{
  var id int64;var k,s string;var n int32;if e:=rows.Scan(&id,&k,&n,&s);e!=nil{return e};f:=m[id];if f==nil{return ErrReadback}
  switch k{case "pairwise":return appendChild(&f.value.PairwiseCiphers,f.counts[0],n,s);case "akm":return appendChild(&f.value.AKMSuites,f.counts[1],n,s);default:return ErrReadback}
 });if e!=nil{return nil,e}
 e=visit(ctx,tx,`SELECT fact_id,ordinal,element_id,extension_id,declared_length,decode_state FROM pathfinder.sensor_wifi_ie WHERE fact_id=ANY($1) ORDER BY fact_id,ordinal LIMIT $2`,ids,func(rows pgx.Rows)error{
  var id int64;var n int32;var x w.IEDescriptor;if e:=rows.Scan(&id,&n,&x.ElementID,&x.ExtensionID,&x.DeclaredLength,&x.DecodeState);e!=nil{return e};f:=m[id];if f==nil{return ErrReadback};return appendChild(&f.value.IEDescriptors,f.counts[2],n,x)
 });if e!=nil{return nil,e}
 return finishFacts(m,isStageFactReader(tx),func(f *readFact[w.WiFiFacts])bool{return complete(f.value.PairwiseCiphers,f.counts[0])&&complete(f.value.AKMSuites,f.counts[1])&&complete(f.value.IEDescriptors,f.counts[2])})
}

func readClassic(ctx context.Context,tx factReadQuery,ids []int64)(map[int64]w.ClassicFacts,error){
 m:=map[int64]*readFact[w.ClassicFacts]{}
 rows,e:=tx.Query(ctx,`SELECT fact_id,fact_sha256,address_kind,encode(address_value,'hex'),address_namespace,encode(reported_name,'hex'),class_of_device,page_scan_repetition_mode,clock_offset,company_identifier,connection_event,status_code,reason_code,service_count,eir_count FROM pathfinder.sensor_bt_classic_fact WHERE fact_id=ANY($1)`,ids)
 if e!=nil{return nil,e};defer rows.Close()
 budget:=0
 for rows.Next(){
  var id int64;var k,v,ns *string;f:=&readFact[w.ClassicFacts]{counts:make([]*int32,2)};x:=&f.value
  if e=rows.Scan(&id,&f.digest,&k,&v,&ns,&x.NameHex,&x.ClassOfDevice,&x.PageScanRepetitionMode,&x.ClockOffset,&x.CompanyIdentifier,&x.ConnectionEvent,&x.StatusCode,&x.ReasonCode,&f.counts[0],&f.counts[1]);e!=nil{return nil,e}
  if e=childBudget(&budget,f.counts);e!=nil{return nil,e}
  if x.Address,e=addr(k,v,ns);e!=nil{return nil,e}
  if x.Services,e=list[w.ServiceUUID](f.counts[0]);e!=nil{return nil,e}
  if x.EIRDescriptors,e=list[w.ADDescriptor](f.counts[1]);e!=nil{return nil,e}
  m[id]=f
 }
 if e=rows.Err();e!=nil{return nil,e};rows.Close()
 e=visitServices(ctx,tx,"sensor_bt_classic_service",ids,func(id int64,n int32,x w.ServiceUUID)error{f:=m[id];if f==nil{return ErrReadback};return appendChild(&f.value.Services,f.counts[0],n,x)});if e!=nil{return nil,e}
 e=visitAD(ctx,tx,"sensor_bt_classic_eir",ids,func(id int64,n int32,x w.ADDescriptor)error{f:=m[id];if f==nil{return ErrReadback};return appendChild(&f.value.EIRDescriptors,f.counts[1],n,x)});if e!=nil{return nil,e}
 return finishFacts(m,isStageFactReader(tx),func(f *readFact[w.ClassicFacts])bool{return complete(f.value.Services,f.counts[0])&&complete(f.value.EIRDescriptors,f.counts[1])})
}
func readLE(ctx context.Context,tx factReadQuery,ids []int64)(map[int64]w.LEFacts,error){
 m:=map[int64]*readFact[w.LEFacts]{}
 rows,e:=tx.Query(ctx,`SELECT fact_id,fact_sha256,address_kind,encode(address_value,'hex'),address_namespace,encode(reported_name,'hex'),appearance,flags,event_bits,primary_phy,secondary_phy,advertising_sid,periodic_interval_units,data_status,connection_event,status_code,reason_code,service_count,manufacturer_count,ad_count FROM pathfinder.sensor_ble_fact WHERE fact_id=ANY($1)`,ids)
 if e!=nil{return nil,e};defer rows.Close()
 budget:=0
 for rows.Next(){
  var id int64;var k,v,ns *string;f:=&readFact[w.LEFacts]{counts:make([]*int32,3)};x:=&f.value
  if e=rows.Scan(&id,&f.digest,&k,&v,&ns,&x.NameHex,&x.Appearance,&x.Flags,&x.EventBits,&x.PrimaryPHY,&x.SecondaryPHY,&x.AdvertisingSID,&x.PeriodicIntervalUnits,&x.DataStatus,&x.ConnectionEvent,&x.StatusCode,&x.ReasonCode,&f.counts[0],&f.counts[1],&f.counts[2]);e!=nil{return nil,e}
  if e=childBudget(&budget,f.counts);e!=nil{return nil,e}
  if x.Address,e=addr(k,v,ns);e!=nil{return nil,e}
  if x.Services,e=list[w.ServiceUUID](f.counts[0]);e!=nil{return nil,e}
  if x.ManufacturerIDs,e=list[uint16](f.counts[1]);e!=nil{return nil,e}
  if x.ADDescriptors,e=list[w.ADDescriptor](f.counts[2]);e!=nil{return nil,e}
  m[id]=f
 }
 if e=rows.Err();e!=nil{return nil,e};rows.Close()
 e=visitServices(ctx,tx,"sensor_ble_service",ids,func(id int64,n int32,x w.ServiceUUID)error{f:=m[id];if f==nil{return ErrReadback};return appendChild(&f.value.Services,f.counts[0],n,x)});if e!=nil{return nil,e}
 e=visitAD(ctx,tx,"sensor_ble_ad",ids,func(id int64,n int32,x w.ADDescriptor)error{f:=m[id];if f==nil{return ErrReadback};return appendChild(&f.value.ADDescriptors,f.counts[2],n,x)});if e!=nil{return nil,e}
 e=visit(ctx,tx,`SELECT fact_id,ordinal,company_identifier FROM pathfinder.sensor_ble_manufacturer WHERE fact_id=ANY($1) ORDER BY fact_id,ordinal LIMIT $2`,ids,func(rows pgx.Rows)error{
  var id int64;var n int32;var x uint16;if e:=rows.Scan(&id,&n,&x);e!=nil{return e};f:=m[id];if f==nil{return ErrReadback};return appendChild(&f.value.ManufacturerIDs,f.counts[1],n,x)
 });if e!=nil{return nil,e}
 return finishFacts(m,isStageFactReader(tx),func(f *readFact[w.LEFacts])bool{return complete(f.value.Services,f.counts[0])&&complete(f.value.ManufacturerIDs,f.counts[1])&&complete(f.value.ADDescriptors,f.counts[2])})
}

func childBudget(total *int,counts []*int32)error{
 for _,n:=range counts{if n!=nil{if *n<0||*n>w.MaxChildren||int(*n)>MaxChildren-*total{return ErrCapacity};*total+=int(*n)}}
 return nil
}
func visit(ctx context.Context,tx factReadQuery,q string,ids []int64,fn func(pgx.Rows)error)error{
 rows,e:=tx.Query(ctx,q,ids,MaxChildren+1);if e!=nil{return e};defer rows.Close()
 n:=0;for rows.Next(){n++;if n>MaxChildren{return ErrCapacity};if e=fn(rows);e!=nil{return e}};return rows.Err()
}
func visitServices(ctx context.Context,tx factReadQuery,table string,ids []int64,fn func(int64,int32,w.ServiceUUID)error)error{
 return visit(ctx,tx,"SELECT fact_id,ordinal,uuid_width,encode(uuid_bytes,'hex') FROM pathfinder."+table+" WHERE fact_id=ANY($1) ORDER BY fact_id,ordinal LIMIT $2",ids,func(rows pgx.Rows)error{
  var id int64;var n int32;var x w.ServiceUUID;if e:=rows.Scan(&id,&n,&x.Width,&x.BytesHex);e!=nil{return e};return fn(id,n,x)
 })
}
func visitAD(ctx context.Context,tx factReadQuery,table string,ids []int64,fn func(int64,int32,w.ADDescriptor)error)error{
 return visit(ctx,tx,"SELECT fact_id,ordinal,ad_type,declared_length,decode_state FROM pathfinder."+table+" WHERE fact_id=ANY($1) ORDER BY fact_id,ordinal LIMIT $2",ids,func(rows pgx.Rows)error{
  var id int64;var n int32;var x w.ADDescriptor;if e:=rows.Scan(&id,&n,&x.ADType,&x.DeclaredLength,&x.DecodeState);e!=nil{return e};return fn(id,n,x)
 })
}
