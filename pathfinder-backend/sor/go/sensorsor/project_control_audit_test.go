package sensorsor

// Independent, test-only traversal of the actual wire struct tags. This
// must not call the generated A mapper to construct expected values.
// Unique field values expose omissions and transpositions; sparse cases
// exercise nil/zero semantics. No reflection enters the runtime path.
import(
 "encoding/hex"
 "fmt"
 "net"
 "net/netip"
 "reflect"
 "strings"
 "testing"
 "time"

 protocol "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationprotocol"
)

var auditSQLTypes=map[string]map[string]string{
 "sensor_observation_control":{"observation_at":"timestamptz","observation_id":"uuid","frame_state":"text","vlan_count":"integer","fragment_present":"boolean","protocol_kind":"text"},
 "sensor_observation_vlan_tag":{"observation_at":"timestamptz","observation_id":"uuid","ordinal_1":"integer","tpid":"integer","tci":"integer"},
 "sensor_observation_fragment":{"observation_at":"timestamptz","observation_id":"uuid","offset_units":"integer","more":"boolean","identification":"bigint"},
 "sensor_observation_stp":{"observation_at":"timestamptz","observation_id":"uuid","encapsulation":"text","state":"text","header_present":"boolean","header_protocol_id":"integer","header_version":"integer","header_type":"integer","configuration_present":"boolean","configuration_flags":"integer","configuration_root_priority_system_id":"integer","configuration_root_mac":"macaddr","configuration_root_path_cost":"bigint","configuration_bridge_priority_system_id":"integer","configuration_bridge_mac":"macaddr","configuration_port_id":"integer","configuration_message_age_256s":"integer","configuration_max_age_256s":"integer","configuration_hello_time_256s":"integer","configuration_forward_delay_256s":"integer","version1_length":"integer","mstp_present":"boolean","mstp_version3_length":"integer","mstp_format_selector":"integer","mstp_configuration_name_hex":"bytea","mstp_revision":"integer","mstp_digest_hex":"bytea","mstp_internal_root_path_cost":"bigint","mstp_cist_bridge_priority_system_id":"integer","mstp_cist_bridge_mac":"macaddr","mstp_remaining_hops":"integer","mstp_instances_count":"integer","originating_vlan":"integer"},
 "sensor_observation_stp_mstp_instances":{"observation_at":"timestamptz","observation_id":"uuid","ordinal_1":"integer","flags":"integer","regional_root_priority_system_id":"integer","regional_root_mac":"macaddr","internal_root_path_cost":"bigint","bridge_priority":"integer","port_priority":"integer","remaining_hops":"integer"},
 "sensor_observation_cdp":{"observation_at":"timestamptz","observation_id":"uuid","state":"text","header_present":"boolean","header_version":"integer","header_ttl_seconds":"integer","header_checksum":"integer","tlvs_count":"integer"},
 "sensor_observation_cdp_tlvs":{"observation_at":"timestamptz","observation_id":"uuid","ordinal_1":"integer","type":"integer","length":"integer","state":"text","text":"bytea","text_hex":"bytea","capabilities":"bigint","native_vlan":"integer","duplex":"integer","mtu":"bigint","address_count":"bigint","addresses_count":"integer"},
 "sensor_observation_cdp_tlvs_addresses":{"observation_at":"timestamptz","observation_id":"uuid","ordinal_1":"integer","ordinal_2":"integer","protocol_type":"integer","protocol_hex":"bytea","address_length":"integer","ip":"inet","state":"text"},
 "sensor_observation_lldp":{"observation_at":"timestamptz","observation_id":"uuid","state":"text","tlvs_count":"integer"},
 "sensor_observation_lldp_tlvs":{"observation_at":"timestamptz","observation_id":"uuid","ordinal_1":"integer","type":"integer","length":"integer","state":"text","identifier_present":"boolean","identifier_subtype":"integer","identifier_value_hex":"bytea","identifier_mac":"macaddr","identifier_ip":"inet","identifier_text":"bytea","text":"bytea","text_hex":"bytea","ttl_seconds":"integer","capabilities_present":"boolean","capabilities_supported":"integer","capabilities_enabled":"integer","management_present":"boolean","management_address_family":"integer","management_address_hex":"bytea","management_ip":"inet","management_interface_subtype":"integer","management_interface_number":"bigint","management_oid_hex":"bytea","organization_present":"boolean","organization_oui":"bigint","organization_subtype":"integer","organization_port_vlan":"integer","organization_med_capabilities":"integer","organization_med_device_class":"integer","organization_med_policy_present":"boolean","organization_med_policy_application":"integer","organization_med_policy_unknown":"boolean","organization_med_policy_tagged":"boolean","organization_med_policy_reserved":"boolean","organization_med_policy_vlan":"integer","organization_med_policy_priority":"integer","organization_med_policy_dscp":"integer"},
 "sensor_observation_dhcp_v4":{"observation_at":"timestamptz","observation_id":"uuid","state":"text","header_present":"boolean","header_operation":"integer","header_hardware_type":"integer","header_hardware_length":"integer","header_hops":"integer","header_transaction_id":"bigint","header_seconds":"integer","header_flags":"integer","header_client_ip":"inet","header_your_ip":"inet","header_server_ip":"inet","header_relay_ip":"inet","header_hardware_address_hex":"bytea","options_count":"integer"},
 "sensor_observation_dhcp_v4_options":{"observation_at":"timestamptz","observation_id":"uuid","ordinal_1":"integer","area":"text","code":"integer","length":"integer","state":"text","number":"bigint","addresses":"inet[]","text":"bytea","text_hex":"bytea","identifier_hex":"bytea","requested_options":"bytea"},
 "sensor_observation_nd":{"observation_at":"timestamptz","observation_id":"uuid","state":"text","type":"integer","code":"integer","checksum":"integer","reserved":"bigint","target":"inet","destination":"inet","router_present":"boolean","router_current_hop_limit":"integer","router_flags":"integer","router_router_lifetime_seconds":"integer","router_reachable_time_ms":"bigint","router_retrans_timer_ms":"bigint","advertisement_flags":"bigint","options_count":"integer"},
 "sensor_observation_nd_options":{"observation_at":"timestamptz","observation_id":"uuid","ordinal_1":"integer","type":"integer","length_units":"integer","state":"text","link_address_hex":"bytea","prefix":"inet","prefix_length":"integer","flags":"integer","valid_lifetime":"bigint","preferred_lifetime":"bigint","lifetime":"bigint","mtu":"bigint","addresses":"inet[]","names":"bytea[]"},
 "sensor_observation_eapol":{"observation_at":"timestamptz","observation_id":"uuid","state":"text","version":"integer","packet_type":"integer","body_length":"integer","eap_present":"boolean","eap_code":"integer","eap_identifier":"integer","eap_length":"integer","eap_method":"integer","eap_expanded_vendor_id":"bigint","eap_expanded_vendor_type":"bigint","eap_identity_length":"integer","key_descriptor_type":"integer"},
 "sensor_observation_radius":{"observation_at":"timestamptz","observation_id":"uuid","state":"text","header_present":"boolean","header_code":"integer","header_identifier":"integer","header_length":"integer","attributes_count":"integer"},
 "sensor_observation_radius_attributes":{"observation_at":"timestamptz","observation_id":"uuid","ordinal_1":"integer","type":"integer","length":"integer","state":"text","text":"bytea","text_hex":"bytea","number":"bigint","address":"inet","vendor_id":"bigint"},
 "sensor_observation_llmnr":{"observation_at":"timestamptz","observation_id":"uuid","protocol":"text","state":"text","header_present":"boolean","header_id":"integer","header_flags":"integer","header_question_count":"integer","header_answer_count":"integer","header_authority_count":"integer","header_additional_count":"integer","questions_count":"integer","records_count":"integer"},
 "sensor_observation_llmnr_questions":{"observation_at":"timestamptz","observation_id":"uuid","ordinal_1":"integer","name":"bytea","type":"integer","class":"integer"},
 "sensor_observation_llmnr_records":{"observation_at":"timestamptz","observation_id":"uuid","ordinal_1":"integer","section":"text","name":"bytea","type":"integer","class":"integer","ttl":"bigint","length":"integer","state":"text","addresses":"inet[]","target":"bytea","nb_addresses_count":"integer"},
 "sensor_observation_llmnr_records_nb_addresses":{"observation_at":"timestamptz","observation_id":"uuid","ordinal_1":"integer","ordinal_2":"integer","flags":"integer","ip":"inet"},
 "sensor_observation_nbns":{"observation_at":"timestamptz","observation_id":"uuid","protocol":"text","state":"text","header_present":"boolean","header_id":"integer","header_flags":"integer","header_question_count":"integer","header_answer_count":"integer","header_authority_count":"integer","header_additional_count":"integer","questions_count":"integer","records_count":"integer"},
 "sensor_observation_nbns_questions":{"observation_at":"timestamptz","observation_id":"uuid","ordinal_1":"integer","name":"bytea","type":"integer","class":"integer"},
 "sensor_observation_nbns_records":{"observation_at":"timestamptz","observation_id":"uuid","ordinal_1":"integer","section":"text","name":"bytea","type":"integer","class":"integer","ttl":"bigint","length":"integer","state":"text","addresses":"inet[]","target":"bytea","nb_addresses_count":"integer"},
 "sensor_observation_nbns_records_nb_addresses":{"observation_at":"timestamptz","observation_id":"uuid","ordinal_1":"integer","ordinal_2":"integer","flags":"integer","ip":"inet"},
 "sensor_observation_eigrp":{"observation_at":"timestamptz","observation_id":"uuid","state":"text","header_present":"boolean","header_version":"integer","header_opcode":"integer","header_checksum":"integer","header_flags":"bigint","header_sequence":"bigint","header_acknowledgment":"bigint","header_virtual_router_id":"integer","header_autonomous_system":"integer","tlvs_count":"integer"},
 "sensor_observation_eigrp_tlvs":{"observation_at":"timestamptz","observation_id":"uuid","ordinal_1":"integer","type":"integer","length":"integer","state":"text","metric_coefficients":"bytea","hold_seconds":"integer","software_version":"bytea","multicast_sequence":"bigint"},
 "sensor_observation_ospf":{"observation_at":"timestamptz","observation_id":"uuid","state":"text","header_present":"boolean","header_version":"integer","header_type":"integer","header_length":"integer","header_router_id":"inet","header_area_id":"inet","header_checksum":"integer","header_authentication_type":"integer","header_instance_id":"integer","hello_present":"boolean","hello_network_mask":"inet","hello_interface_id":"bigint","hello_hello_interval":"integer","hello_dead_interval":"bigint","hello_options":"bigint","hello_priority":"integer","hello_designated_router":"inet","hello_backup_designated_router":"inet","hello_neighbors":"inet[]"},
 "sensor_observation_igmp":{"observation_at":"timestamptz","observation_id":"uuid","state":"text","type":"integer","code":"integer","checksum":"integer","group_address":"inet","query_flags":"integer","query_interval_code":"integer","sources":"inet[]","groups_count":"integer"},
 "sensor_observation_igmp_groups":{"observation_at":"timestamptz","observation_id":"uuid","ordinal_1":"integer","type":"integer","address":"inet","auxiliary_words":"integer","sources":"inet[]"},
 "sensor_observation_lacp":{"observation_at":"timestamptz","observation_id":"uuid","state":"text","subtype":"integer","version":"integer","tlvs_count":"integer"},
 "sensor_observation_lacp_tlvs":{"observation_at":"timestamptz","observation_id":"uuid","ordinal_1":"integer","type":"integer","length":"integer","state":"text","participant_present":"boolean","participant_system_priority":"integer","participant_system_mac":"macaddr","participant_key":"integer","participant_port_priority":"integer","participant_port":"integer","participant_state":"integer","collector_max_delay":"integer"},
 "sensor_observation_dhcp_v6":{"observation_at":"timestamptz","observation_id":"uuid","message_ordinal":"integer","parent_message_ordinal":"integer","parent_option_ordinal":"integer","state":"text","message_type":"integer","transaction_id":"integer","relay_present":"boolean","relay_hop_count":"integer","relay_link_address":"inet","relay_peer_address":"inet","option_count":"integer"},
 "sensor_observation_dhcp_v6_option":{"observation_at":"timestamptz","observation_id":"uuid","message_ordinal":"integer","option_ordinal":"integer","parent_option_ordinal":"integer","sibling_ordinal":"integer","code":"integer","length":"integer","state":"text","identifier_hex":"bytea","iaid":"bigint","t1":"bigint","t2":"bigint","preferred_lifetime":"bigint","valid_lifetime":"bigint","prefix_length":"integer","addresses":"inet[]","status_code":"integer","requested_options":"integer[]","child_count":"integer","relay_message_present":"boolean"},
}

func auditFieldName(table,key string)string{
 if table=="sensor_observation_igmp"&&key=="group"{return "group_address"}
 return key
}
func auditFixture(v reflect.Value,table,prefix string,n *int,depth int){
 if depth>10{panic("unexpected non-DHCP recursive type")}
 for i:=0;i<v.NumField();i++{
  f:=v.Type().Field(i)
  key:=prefix+strings.Split(f.Tag.Get("json"),",")[0]
  field:=v.Field(i)
  if field.Kind()==reflect.Pointer{field.Set(reflect.New(field.Type().Elem()));field=field.Elem()}
  if field.Kind()==reflect.Struct{auditFixture(field,table,key+"_",n,depth+1);continue}
  *n=*n+1
  typ:=auditSQLTypes[table][auditFieldName(table,key)]
  if field.Kind()==reflect.Slice{
   field.Set(reflect.MakeSlice(field.Type(),2,2))
   for j:=0;j<field.Len();j++{
    item:=field.Index(j)
    if item.Kind()==reflect.Struct{auditFixture(item,table+"_"+key,"",n,depth+1)}else{*n=*n+1;auditScalar(item,typ,key,*n)}
   }
   continue
  }
  auditScalar(field,typ,key,*n)
 }
}
func auditScalar(v reflect.Value,typ,key string,n int){
 switch v.Kind(){
 case reflect.Bool:v.SetBool(n%2==0)
 case reflect.Uint8:v.SetUint(uint64(n%251+1))
 case reflect.Uint16,reflect.Uint32:v.SetUint(uint64(n+100))
 case reflect.String:
  switch{
  case typ=="inet"||typ=="inet[]":v.SetString(fmt.Sprintf("2001:db8::%x",n))
  case typ=="macaddr":v.SetString(fmt.Sprintf("02:00:00:00:%02x:%02x",n>>8,n&255))
  case strings.HasSuffix(key,"_hex"):v.SetString(fmt.Sprintf("%04x",n))
  case v.Type().Name()=="DecodeState":v.SetString([]string{"complete","truncated","unsupported","malformed"}[n%4])
  case typ=="bytea"||typ=="bytea[]":v.SetString(fmt.Sprintf("field-%d\x00",n))
  default:v.SetString(fmt.Sprintf("field-%d",n))
  }
 default:panic("unexpected fixture "+v.Type().String())
 }
}
type auditRows map[string][]map[string]any
func auditExpected(t *testing.T,rows auditRows,table string,v reflect.Value,keys map[string]any){
 t.Helper()
 values:=make(map[string]any,len(auditSQLTypes[table]))
 for k,x:=range keys{values[k]=x}
 for k:=range auditSQLTypes[table]{if _,ok:=values[k];!ok{values[k]=nil}}
 var walk func(reflect.Value,string)
 walk=func(x reflect.Value,prefix string){
  for i:=0;i<x.NumField();i++{
   f:=x.Type().Field(i);tag:=strings.Split(f.Tag.Get("json"),",")
   key:=prefix+tag[0];col:=auditFieldName(table,key)
   field:=x.Field(i);omit:=len(tag)>1
   if field.Kind()==reflect.Pointer{
    if field.Type().Elem().Kind()==reflect.Struct{values[key+"_present"]=field.IsValid()&&!field.IsNil()}
    if field.IsNil(){continue}
    field=field.Elem()
   }
   switch {
   case field.Kind()==reflect.Struct:walk(field,key+"_")
   case field.Kind()==reflect.Slice&&field.Type().Elem().Kind()==reflect.Struct:
    if omit||!field.IsNil(){values[key+"_count"]=field.Len()}
    for j:=0;j<field.Len();j++{
     k:=make(map[string]any,len(keys)+1);for a,b:=range keys{k[a]=b}
     k[fmt.Sprintf("ordinal_%d",len(keys)-1)]=j
     auditExpected(t,rows,table+"_"+key,field.Index(j),k)
    }
   default:
    typ,ok:=auditSQLTypes[table][col];if !ok{t.Fatalf("unmapped field %s.%s",table,col)}
    values[col]=auditValue(t,field,typ,key,omit)
   }
  }
 }
 walk(v,"");rows[table]=append(rows[table],values)
}
func auditValue(t *testing.T,v reflect.Value,typ,key string,omit bool)any{
 t.Helper()
 switch typ{
 case "text":return v.String()
 case "boolean":return v.Bool()
 case "integer":return int(v.Uint())
 case "bigint":return int64(v.Uint())
 case "bytea":
  if v.Kind()==reflect.Slice{if v.IsNil()||omit&&v.Len()==0{return nil};return append([]byte{},v.Bytes()...)}
  if strings.HasSuffix(key,"_hex"){b,err:=hex.DecodeString(v.String());if err!=nil{t.Fatal(err)};return b}
  return []byte(v.String())
 case "inet":return netip.MustParseAddr(v.String())
 case "macaddr":m,err:=net.ParseMAC(v.String());if err!=nil{t.Fatal(err)};return m
 case "inet[]":
  if v.IsNil()||omit&&v.Len()==0{return nil}
  a:=make([]netip.Addr,v.Len());for i:=range a{a[i]=netip.MustParseAddr(v.Index(i).String())};return a
 case "bytea[]":
  if v.IsNil()||omit&&v.Len()==0{return nil}
  a:=make([][]byte,v.Len());for i:=range a{a[i]=[]byte(v.Index(i).String())};return a
 }
 t.Fatalf("unhandled audit type %s",typ);return nil
}
func auditCompare(t *testing.T,e *Evidence,want auditRows){
 t.Helper()
 if len(e.Tables)!=len(want){t.Fatalf("table count %d != %d",len(e.Tables),len(want))}
 for name,expected:=range want{
  got:=e.Tables[name];if got==nil||got.RowCount()!=len(expected){t.Fatalf("%s row count",name)}
  if len(got.Names)!=len(auditSQLTypes[name]){t.Fatalf("%s column count",name)}
  for i,row:=range expected{
   for j,col:=range got.Names{
    if v,ok:=row[col];!ok||!reflect.DeepEqual(v,got.NativeRows[i][j]){t.Fatalf("%s[%d].%s expected %#v actual %#v",name,i,col,v,got.NativeRows[i][j])}
   }
  }
 }
}
func TestControlFieldMappingAudit(t *testing.T){
 at:=time.Unix(1796500000,123).UTC();id:="00000000-0000-0000-0000-000000000001"
 const root="sensor_observation_"
 for _,tc:=range []struct{name string;model any;run func(*controlProjector,any)}{
  {"stp",&protocol.SpanningTree{},func(p *controlProjector,x any){p.project_stp(*x.(*protocol.SpanningTree))}},
  {"cdp",&protocol.CDP{},func(p *controlProjector,x any){p.project_cdp(*x.(*protocol.CDP))}},
  {"lldp",&protocol.LLDP{},func(p *controlProjector,x any){p.project_lldp(*x.(*protocol.LLDP))}},
  {"dhcp_v4",&protocol.DHCPv4{},func(p *controlProjector,x any){p.project_dhcp_v4(*x.(*protocol.DHCPv4))}},
  {"nd",&protocol.NeighborDiscovery{},func(p *controlProjector,x any){p.project_nd(*x.(*protocol.NeighborDiscovery))}},
  {"eapol",&protocol.EAPOL{},func(p *controlProjector,x any){p.project_eapol(*x.(*protocol.EAPOL))}},
  {"radius",&protocol.RADIUS{},func(p *controlProjector,x any){p.project_radius(*x.(*protocol.RADIUS))}},
  {"llmnr",&protocol.LocalName{},func(p *controlProjector,x any){p.project_llmnr(*x.(*protocol.LocalName))}},
  {"nbns",&protocol.LocalName{},func(p *controlProjector,x any){p.project_nbns(*x.(*protocol.LocalName))}},
  {"eigrp",&protocol.EIGRP{},func(p *controlProjector,x any){p.project_eigrp(*x.(*protocol.EIGRP))}},
  {"ospf",&protocol.OSPF{},func(p *controlProjector,x any){p.project_ospf(*x.(*protocol.OSPF))}},
  {"igmp",&protocol.IGMP{},func(p *controlProjector,x any){p.project_igmp(*x.(*protocol.IGMP))}},
  {"lacp",&protocol.SlowProtocol{},func(p *controlProjector,x any){p.project_lacp(*x.(*protocol.SlowProtocol))}},
 }{
  t.Run(tc.name,func(t *testing.T){
   n:=0;value:=reflect.ValueOf(tc.model).Elem()
   auditFixture(value,root+tc.name,"",&n,0)
   for i:=0;i<2;i++{
    if i==1{value.Set(reflect.Zero(value.Type()))}
    e:=NewRelationalNative();p:=controlProjector{e:e,at:at,id:id}
    tc.run(&p,tc.model);if p.err!=nil{t.Fatal(p.err)}
    want:=auditRows{}
    auditExpected(t,want,root+tc.name,value,map[string]any{"observation_at":at,"observation_id":id})
    auditCompare(t,e,want)
   }
  })
 }
}
