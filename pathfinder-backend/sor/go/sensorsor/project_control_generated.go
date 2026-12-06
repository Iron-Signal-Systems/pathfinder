// Generated typed row projection for the candidate control schema.
// SQL column order is explicit; no reflection or JSON projection on A.
package sensorsor

import protocol "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationprotocol"

var candidateControlSchema=map[string][]string{
 "sensor_observation_control":{"observation_at","observation_id","frame_state","vlan_count","fragment_present","protocol_kind"},
 "sensor_observation_vlan_tag":{"observation_at","observation_id","ordinal_1","tpid","tci"},
 "sensor_observation_fragment":{"observation_at","observation_id","offset_units","more","identification"},
 "sensor_observation_stp":{"observation_at","observation_id","encapsulation","state","header_present","header_protocol_id","header_version","header_type","configuration_present","configuration_flags","configuration_root_priority_system_id","configuration_root_mac","configuration_root_path_cost","configuration_bridge_priority_system_id","configuration_bridge_mac","configuration_port_id","configuration_message_age_256s","configuration_max_age_256s","configuration_hello_time_256s","configuration_forward_delay_256s","version1_length","mstp_present","mstp_version3_length","mstp_format_selector","mstp_configuration_name_hex","mstp_revision","mstp_digest_hex","mstp_internal_root_path_cost","mstp_cist_bridge_priority_system_id","mstp_cist_bridge_mac","mstp_remaining_hops","mstp_instances_count","originating_vlan"},
 "sensor_observation_stp_mstp_instances":{"observation_at","observation_id","ordinal_1","flags","regional_root_priority_system_id","regional_root_mac","internal_root_path_cost","bridge_priority","port_priority","remaining_hops"},
 "sensor_observation_cdp":{"observation_at","observation_id","state","header_present","header_version","header_ttl_seconds","header_checksum","tlvs_count"},
 "sensor_observation_cdp_tlvs":{"observation_at","observation_id","ordinal_1","type","length","state","text","text_hex","capabilities","native_vlan","duplex","mtu","address_count","addresses_count"},
 "sensor_observation_cdp_tlvs_addresses":{"observation_at","observation_id","ordinal_1","ordinal_2","protocol_type","protocol_hex","address_length","ip","state"},
 "sensor_observation_lldp":{"observation_at","observation_id","state","tlvs_count"},
 "sensor_observation_lldp_tlvs":{"observation_at","observation_id","ordinal_1","type","length","state","identifier_present","identifier_subtype","identifier_value_hex","identifier_mac","identifier_ip","identifier_text","text","text_hex","ttl_seconds","capabilities_present","capabilities_supported","capabilities_enabled","management_present","management_address_family","management_address_hex","management_ip","management_interface_subtype","management_interface_number","management_oid_hex","organization_present","organization_oui","organization_subtype","organization_port_vlan","organization_med_capabilities","organization_med_device_class","organization_med_policy_present","organization_med_policy_application","organization_med_policy_unknown","organization_med_policy_tagged","organization_med_policy_reserved","organization_med_policy_vlan","organization_med_policy_priority","organization_med_policy_dscp"},
 "sensor_observation_dhcp_v4":{"observation_at","observation_id","state","header_present","header_operation","header_hardware_type","header_hardware_length","header_hops","header_transaction_id","header_seconds","header_flags","header_client_ip","header_your_ip","header_server_ip","header_relay_ip","header_hardware_address_hex","options_count"},
 "sensor_observation_dhcp_v4_options":{"observation_at","observation_id","ordinal_1","area","code","length","state","number","addresses","text","text_hex","identifier_hex","requested_options"},
 "sensor_observation_nd":{"observation_at","observation_id","state","type","code","checksum","reserved","target","destination","router_present","router_current_hop_limit","router_flags","router_router_lifetime_seconds","router_reachable_time_ms","router_retrans_timer_ms","advertisement_flags","options_count"},
 "sensor_observation_nd_options":{"observation_at","observation_id","ordinal_1","type","length_units","state","link_address_hex","prefix","prefix_length","flags","valid_lifetime","preferred_lifetime","lifetime","mtu","addresses","names"},
 "sensor_observation_eapol":{"observation_at","observation_id","state","version","packet_type","body_length","eap_present","eap_code","eap_identifier","eap_length","eap_method","eap_expanded_vendor_id","eap_expanded_vendor_type","eap_identity_length","key_descriptor_type"},
 "sensor_observation_radius":{"observation_at","observation_id","state","header_present","header_code","header_identifier","header_length","attributes_count"},
 "sensor_observation_radius_attributes":{"observation_at","observation_id","ordinal_1","type","length","state","text","text_hex","number","address","vendor_id"},
 "sensor_observation_llmnr":{"observation_at","observation_id","protocol","state","header_present","header_id","header_flags","header_question_count","header_answer_count","header_authority_count","header_additional_count","questions_count","records_count"},
 "sensor_observation_llmnr_questions":{"observation_at","observation_id","ordinal_1","name","type","class"},
 "sensor_observation_llmnr_records":{"observation_at","observation_id","ordinal_1","section","name","type","class","ttl","length","state","addresses","target","nb_addresses_count"},
 "sensor_observation_llmnr_records_nb_addresses":{"observation_at","observation_id","ordinal_1","ordinal_2","flags","ip"},
 "sensor_observation_nbns":{"observation_at","observation_id","protocol","state","header_present","header_id","header_flags","header_question_count","header_answer_count","header_authority_count","header_additional_count","questions_count","records_count"},
 "sensor_observation_nbns_questions":{"observation_at","observation_id","ordinal_1","name","type","class"},
 "sensor_observation_nbns_records":{"observation_at","observation_id","ordinal_1","section","name","type","class","ttl","length","state","addresses","target","nb_addresses_count"},
 "sensor_observation_nbns_records_nb_addresses":{"observation_at","observation_id","ordinal_1","ordinal_2","flags","ip"},
 "sensor_observation_eigrp":{"observation_at","observation_id","state","header_present","header_version","header_opcode","header_checksum","header_flags","header_sequence","header_acknowledgment","header_virtual_router_id","header_autonomous_system","tlvs_count"},
 "sensor_observation_eigrp_tlvs":{"observation_at","observation_id","ordinal_1","type","length","state","metric_coefficients","hold_seconds","software_version","multicast_sequence"},
 "sensor_observation_ospf":{"observation_at","observation_id","state","header_present","header_version","header_type","header_length","header_router_id","header_area_id","header_checksum","header_authentication_type","header_instance_id","hello_present","hello_network_mask","hello_interface_id","hello_hello_interval","hello_dead_interval","hello_options","hello_priority","hello_designated_router","hello_backup_designated_router","hello_neighbors"},
 "sensor_observation_igmp":{"observation_at","observation_id","state","type","code","checksum","group_address","query_flags","query_interval_code","sources","groups_count"},
 "sensor_observation_igmp_groups":{"observation_at","observation_id","ordinal_1","type","address","auxiliary_words","sources"},
 "sensor_observation_lacp":{"observation_at","observation_id","state","subtype","version","tlvs_count"},
 "sensor_observation_lacp_tlvs":{"observation_at","observation_id","ordinal_1","type","length","state","participant_present","participant_system_priority","participant_system_mac","participant_key","participant_port_priority","participant_port","participant_state","collector_max_delay"},
 "sensor_observation_dhcp_v6":{"observation_at","observation_id","message_ordinal","parent_message_ordinal","parent_option_ordinal","state","message_type","transaction_id","relay_present","relay_hop_count","relay_link_address","relay_peer_address","option_count"},
 "sensor_observation_dhcp_v6_option":{"observation_at","observation_id","message_ordinal","option_ordinal","parent_option_ordinal","sibling_ordinal","code","length","state","identifier_hex","iaid","t1","t2","preferred_lifetime","valid_lifetime","prefix_length","addresses","status_code","requested_options","child_count","relay_message_present"},
}

// CandidateControlCopyOrder is parent-first, including the deferred DHCPv6 relay FK.
var CandidateControlCopyOrder=[]string{
 "sensor_observation_control",
 "sensor_observation_vlan_tag",
 "sensor_observation_fragment",
 "sensor_observation_stp",
 "sensor_observation_stp_mstp_instances",
 "sensor_observation_cdp",
 "sensor_observation_cdp_tlvs",
 "sensor_observation_cdp_tlvs_addresses",
 "sensor_observation_lldp",
 "sensor_observation_lldp_tlvs",
 "sensor_observation_dhcp_v4",
 "sensor_observation_dhcp_v4_options",
 "sensor_observation_nd",
 "sensor_observation_nd_options",
 "sensor_observation_eapol",
 "sensor_observation_radius",
 "sensor_observation_radius_attributes",
 "sensor_observation_llmnr",
 "sensor_observation_llmnr_questions",
 "sensor_observation_llmnr_records",
 "sensor_observation_llmnr_records_nb_addresses",
 "sensor_observation_nbns",
 "sensor_observation_nbns_questions",
 "sensor_observation_nbns_records",
 "sensor_observation_nbns_records_nb_addresses",
 "sensor_observation_eigrp",
 "sensor_observation_eigrp_tlvs",
 "sensor_observation_ospf",
 "sensor_observation_igmp",
 "sensor_observation_igmp_groups",
 "sensor_observation_lacp",
 "sensor_observation_lacp_tlvs",
 "sensor_observation_dhcp_v6",
 "sensor_observation_dhcp_v6_option",
}

func(p *controlProjector) project_vlan_tag(v protocol.VLANTag, o1 int){
 row:=make([]any,0,5);row=append(row,p.at,p.id,o1)
 row=append(row,int(v.TPID))
 row=append(row,int(v.TCI))
 p.add("sensor_observation_vlan_tag",row)

}

func(p *controlProjector) project_fragment(v protocol.IPFragment){
 row:=make([]any,0,5);row=append(row,p.at,p.id)
 row=append(row,int(v.OffsetUnits))
 row=append(row,v.More)
 row=append(row,int64(v.Identification))
 p.add("sensor_observation_fragment",row)

}

func(p *controlProjector) project_stp(v protocol.SpanningTree){
 row:=make([]any,0,33);row=append(row,p.at,p.id)
 row=append(row,string(v.Encapsulation))
 row=append(row,string(v.State))
 row=append(row,v.Header!=nil)
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).ProtocolID)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).Version)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).Type)}))
 row=append(row,v.Configuration!=nil)
 row=append(row,nilIf(v.Configuration!=nil,func()any{return int((v.Configuration).Flags)}))
 row=append(row,nilIf(v.Configuration!=nil,func()any{return int((v.Configuration).Root.PrioritySystemID)}))
 row=append(row,nilIf(v.Configuration!=nil,func()any{return p.mac((v.Configuration).Root.MAC)}))
 row=append(row,nilIf(v.Configuration!=nil,func()any{return int64((v.Configuration).RootPathCost)}))
 row=append(row,nilIf(v.Configuration!=nil,func()any{return int((v.Configuration).Bridge.PrioritySystemID)}))
 row=append(row,nilIf(v.Configuration!=nil,func()any{return p.mac((v.Configuration).Bridge.MAC)}))
 row=append(row,nilIf(v.Configuration!=nil,func()any{return int((v.Configuration).PortID)}))
 row=append(row,nilIf(v.Configuration!=nil,func()any{return int((v.Configuration).MessageAge)}))
 row=append(row,nilIf(v.Configuration!=nil,func()any{return int((v.Configuration).MaxAge)}))
 row=append(row,nilIf(v.Configuration!=nil,func()any{return int((v.Configuration).HelloTime)}))
 row=append(row,nilIf(v.Configuration!=nil,func()any{return int((v.Configuration).ForwardDelay)}))
 row=append(row,nilIf(v.Version1Length!=nil,func()any{return int(*v.Version1Length)}))
 row=append(row,v.MSTP!=nil)
 row=append(row,nilIf(v.MSTP!=nil,func()any{return int((v.MSTP).Version3Length)}))
 row=append(row,nilIf(v.MSTP!=nil,func()any{return int((v.MSTP).FormatSelector)}))
 row=append(row,nilIf(v.MSTP!=nil,func()any{return p.hex((v.MSTP).ConfigurationNameHex)}))
 row=append(row,nilIf(v.MSTP!=nil,func()any{return int((v.MSTP).Revision)}))
 row=append(row,nilIf(v.MSTP!=nil,func()any{return p.hex((v.MSTP).DigestHex)}))
 row=append(row,nilIf(v.MSTP!=nil,func()any{return int64((v.MSTP).InternalRootPathCost)}))
 row=append(row,nilIf(v.MSTP!=nil,func()any{return int((v.MSTP).CISTBridge.PrioritySystemID)}))
 row=append(row,nilIf(v.MSTP!=nil,func()any{return p.mac((v.MSTP).CISTBridge.MAC)}))
 row=append(row,nilIf(v.MSTP!=nil,func()any{return int((v.MSTP).RemainingHops)}))
 row=append(row,nilIf(v.MSTP!=nil,func()any{return requiredCount((v.MSTP).Instances)}))
 row=append(row,nilIf(v.OriginatingVLAN!=nil,func()any{return int(*v.OriginatingVLAN)}))
 p.add("sensor_observation_stp",row)
 if v.MSTP!=nil{for i,x:=range (v.MSTP).Instances{p.project_stp_mstp_instances(x,i)}}
}

func(p *controlProjector) project_stp_mstp_instances(v protocol.MSTPInstance, o1 int){
 row:=make([]any,0,10);row=append(row,p.at,p.id,o1)
 row=append(row,int(v.Flags))
 row=append(row,int(v.RegionalRoot.PrioritySystemID))
 row=append(row,p.mac(v.RegionalRoot.MAC))
 row=append(row,int64(v.InternalRootPathCost))
 row=append(row,int(v.BridgePriority))
 row=append(row,int(v.PortPriority))
 row=append(row,int(v.RemainingHops))
 p.add("sensor_observation_stp_mstp_instances",row)

}

func(p *controlProjector) project_cdp(v protocol.CDP){
 row:=make([]any,0,8);row=append(row,p.at,p.id)
 row=append(row,string(v.State))
 row=append(row,v.Header!=nil)
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).Version)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).TTLSeconds)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).Checksum)}))
 row=append(row,requiredCount(v.TLVs))
 p.add("sensor_observation_cdp",row)
 for i,x:=range v.TLVs{p.project_cdp_tlvs(x,i)}
}

func(p *controlProjector) project_cdp_tlvs(v protocol.CDPTLV, o1 int){
 row:=make([]any,0,14);row=append(row,p.at,p.id,o1)
 row=append(row,int(v.Type))
 row=append(row,int(v.Length))
 row=append(row,string(v.State))
 row=append(row,nilIf(v.Text!=nil,func()any{return []byte(*v.Text)}))
 row=append(row,nilIf(v.TextHex!=nil,func()any{return p.hex(*v.TextHex)}))
 row=append(row,nilIf(v.Capabilities!=nil,func()any{return int64(*v.Capabilities)}))
 row=append(row,nilIf(v.NativeVLAN!=nil,func()any{return int(*v.NativeVLAN)}))
 row=append(row,nilIf(v.Duplex!=nil,func()any{return int(*v.Duplex)}))
 row=append(row,nilIf(v.MTU!=nil,func()any{return int64(*v.MTU)}))
 row=append(row,nilIf(v.AddressCount!=nil,func()any{return int64(*v.AddressCount)}))
 row=append(row,len(v.Addresses))
 p.add("sensor_observation_cdp_tlvs",row)
 for i,x:=range v.Addresses{p.project_cdp_tlvs_addresses(x,o1,i)}
}

func(p *controlProjector) project_cdp_tlvs_addresses(v protocol.CDPAddress, o1,o2 int){
 row:=make([]any,0,9);row=append(row,p.at,p.id,o1,o2)
 row=append(row,int(v.ProtocolType))
 row=append(row,p.hex(v.ProtocolHex))
 row=append(row,int(v.AddressLength))
 row=append(row,nilIf(v.IP!=nil,func()any{return p.ip(*v.IP)}))
 row=append(row,string(v.State))
 p.add("sensor_observation_cdp_tlvs_addresses",row)

}

func(p *controlProjector) project_lldp(v protocol.LLDP){
 row:=make([]any,0,4);row=append(row,p.at,p.id)
 row=append(row,string(v.State))
 row=append(row,requiredCount(v.TLVs))
 p.add("sensor_observation_lldp",row)
 for i,x:=range v.TLVs{p.project_lldp_tlvs(x,i)}
}

func(p *controlProjector) project_lldp_tlvs(v protocol.LLDPTLV, o1 int){
 row:=make([]any,0,39);row=append(row,p.at,p.id,o1)
 row=append(row,int(v.Type))
 row=append(row,int(v.Length))
 row=append(row,string(v.State))
 row=append(row,v.Identifier!=nil)
 row=append(row,nilIf(v.Identifier!=nil,func()any{return int((v.Identifier).Subtype)}))
 row=append(row,nilIf(v.Identifier!=nil,func()any{return p.hex((v.Identifier).ValueHex)}))
 row=append(row,nilIf(v.Identifier!=nil && (v.Identifier).MAC!=nil,func()any{return p.mac(*(v.Identifier).MAC)}))
 row=append(row,nilIf(v.Identifier!=nil && (v.Identifier).IP!=nil,func()any{return p.ip(*(v.Identifier).IP)}))
 row=append(row,nilIf(v.Identifier!=nil && (v.Identifier).Text!=nil,func()any{return []byte(*(v.Identifier).Text)}))
 row=append(row,nilIf(v.Text!=nil,func()any{return []byte(*v.Text)}))
 row=append(row,nilIf(v.TextHex!=nil,func()any{return p.hex(*v.TextHex)}))
 row=append(row,nilIf(v.TTLSeconds!=nil,func()any{return int(*v.TTLSeconds)}))
 row=append(row,v.Capabilities!=nil)
 row=append(row,nilIf(v.Capabilities!=nil,func()any{return int((v.Capabilities).Supported)}))
 row=append(row,nilIf(v.Capabilities!=nil,func()any{return int((v.Capabilities).Enabled)}))
 row=append(row,v.Management!=nil)
 row=append(row,nilIf(v.Management!=nil,func()any{return int((v.Management).AddressFamily)}))
 row=append(row,nilIf(v.Management!=nil,func()any{return p.hex((v.Management).AddressHex)}))
 row=append(row,nilIf(v.Management!=nil && (v.Management).IP!=nil,func()any{return p.ip(*(v.Management).IP)}))
 row=append(row,nilIf(v.Management!=nil,func()any{return int((v.Management).InterfaceSubtype)}))
 row=append(row,nilIf(v.Management!=nil,func()any{return int64((v.Management).InterfaceNumber)}))
 row=append(row,nilIf(v.Management!=nil,func()any{return p.hex((v.Management).OIDHex)}))
 row=append(row,v.Organization!=nil)
 row=append(row,nilIf(v.Organization!=nil,func()any{return int64((v.Organization).OUI)}))
 row=append(row,nilIf(v.Organization!=nil,func()any{return int((v.Organization).Subtype)}))
 row=append(row,nilIf(v.Organization!=nil && (v.Organization).PortVLAN!=nil,func()any{return int(*(v.Organization).PortVLAN)}))
 row=append(row,nilIf(v.Organization!=nil && (v.Organization).MEDCapabilities!=nil,func()any{return int(*(v.Organization).MEDCapabilities)}))
 row=append(row,nilIf(v.Organization!=nil && (v.Organization).MEDDeviceClass!=nil,func()any{return int(*(v.Organization).MEDDeviceClass)}))
 row=append(row,nilIf(v.Organization!=nil,func()any{return (v.Organization).MEDPolicy!=nil}))
 row=append(row,nilIf(v.Organization!=nil && (v.Organization).MEDPolicy!=nil,func()any{return int(((v.Organization).MEDPolicy).Application)}))
 row=append(row,nilIf(v.Organization!=nil && (v.Organization).MEDPolicy!=nil,func()any{return ((v.Organization).MEDPolicy).Unknown}))
 row=append(row,nilIf(v.Organization!=nil && (v.Organization).MEDPolicy!=nil,func()any{return ((v.Organization).MEDPolicy).Tagged}))
 row=append(row,nilIf(v.Organization!=nil && (v.Organization).MEDPolicy!=nil,func()any{return ((v.Organization).MEDPolicy).Reserved}))
 row=append(row,nilIf(v.Organization!=nil && (v.Organization).MEDPolicy!=nil,func()any{return int(((v.Organization).MEDPolicy).VLAN)}))
 row=append(row,nilIf(v.Organization!=nil && (v.Organization).MEDPolicy!=nil,func()any{return int(((v.Organization).MEDPolicy).Priority)}))
 row=append(row,nilIf(v.Organization!=nil && (v.Organization).MEDPolicy!=nil,func()any{return int(((v.Organization).MEDPolicy).DSCP)}))
 p.add("sensor_observation_lldp_tlvs",row)

}

func(p *controlProjector) project_dhcp_v4(v protocol.DHCPv4){
 row:=make([]any,0,17);row=append(row,p.at,p.id)
 row=append(row,string(v.State))
 row=append(row,v.Header!=nil)
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).Operation)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).HardwareType)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).HardwareLength)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).Hops)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int64((v.Header).TransactionID)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).Seconds)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).Flags)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return p.ip((v.Header).ClientIP)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return p.ip((v.Header).YourIP)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return p.ip((v.Header).ServerIP)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return p.ip((v.Header).RelayIP)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return p.hex((v.Header).HardwareAddressHex)}))
 row=append(row,requiredCount(v.Options))
 p.add("sensor_observation_dhcp_v4",row)
 for i,x:=range v.Options{p.project_dhcp_v4_options(x,i)}
}

func(p *controlProjector) project_dhcp_v4_options(v protocol.DHCPv4Option, o1 int){
 row:=make([]any,0,13);row=append(row,p.at,p.id,o1)
 row=append(row,string(v.Area))
 row=append(row,int(v.Code))
 row=append(row,int(v.Length))
 row=append(row,string(v.State))
 row=append(row,nilIf(v.Number!=nil,func()any{return int64(*v.Number)}))
 row=append(row,p.ips(v.Addresses,true))
 row=append(row,nilIf(v.Text!=nil,func()any{return []byte(*v.Text)}))
 row=append(row,nilIf(v.TextHex!=nil,func()any{return p.hex(*v.TextHex)}))
 row=append(row,nilIf(v.IdentifierHex!=nil,func()any{return p.hex(*v.IdentifierHex)}))
 row=append(row,optionalBytes(v.RequestedOptions))
 p.add("sensor_observation_dhcp_v4_options",row)

}

func(p *controlProjector) project_nd(v protocol.NeighborDiscovery){
 row:=make([]any,0,17);row=append(row,p.at,p.id)
 row=append(row,string(v.State))
 row=append(row,int(v.Type))
 row=append(row,nilIf(v.Code!=nil,func()any{return int(*v.Code)}))
 row=append(row,nilIf(v.Checksum!=nil,func()any{return int(*v.Checksum)}))
 row=append(row,nilIf(v.Reserved!=nil,func()any{return int64(*v.Reserved)}))
 row=append(row,nilIf(v.Target!=nil,func()any{return p.ip(*v.Target)}))
 row=append(row,nilIf(v.Destination!=nil,func()any{return p.ip(*v.Destination)}))
 row=append(row,v.Router!=nil)
 row=append(row,nilIf(v.Router!=nil,func()any{return int((v.Router).CurrentHopLimit)}))
 row=append(row,nilIf(v.Router!=nil,func()any{return int((v.Router).Flags)}))
 row=append(row,nilIf(v.Router!=nil,func()any{return int((v.Router).RouterLifetimeSeconds)}))
 row=append(row,nilIf(v.Router!=nil,func()any{return int64((v.Router).ReachableTimeMS)}))
 row=append(row,nilIf(v.Router!=nil,func()any{return int64((v.Router).RetransTimerMS)}))
 row=append(row,nilIf(v.AdvertisementFlags!=nil,func()any{return int64(*v.AdvertisementFlags)}))
 row=append(row,requiredCount(v.Options))
 p.add("sensor_observation_nd",row)
 for i,x:=range v.Options{p.project_nd_options(x,i)}
}

func(p *controlProjector) project_nd_options(v protocol.NDOption, o1 int){
 row:=make([]any,0,16);row=append(row,p.at,p.id,o1)
 row=append(row,int(v.Type))
 row=append(row,int(v.LengthUnits))
 row=append(row,string(v.State))
 row=append(row,nilIf(v.LinkAddressHex!=nil,func()any{return p.hex(*v.LinkAddressHex)}))
 row=append(row,nilIf(v.Prefix!=nil,func()any{return p.ip(*v.Prefix)}))
 row=append(row,nilIf(v.PrefixLength!=nil,func()any{return int(*v.PrefixLength)}))
 row=append(row,nilIf(v.Flags!=nil,func()any{return int(*v.Flags)}))
 row=append(row,nilIf(v.ValidLifetime!=nil,func()any{return int64(*v.ValidLifetime)}))
 row=append(row,nilIf(v.PreferredLifetime!=nil,func()any{return int64(*v.PreferredLifetime)}))
 row=append(row,nilIf(v.Lifetime!=nil,func()any{return int64(*v.Lifetime)}))
 row=append(row,nilIf(v.MTU!=nil,func()any{return int64(*v.MTU)}))
 row=append(row,p.ips(v.Addresses,true))
 row=append(row,textBytes(v.Names,true))
 p.add("sensor_observation_nd_options",row)

}

func(p *controlProjector) project_eapol(v protocol.EAPOL){
 row:=make([]any,0,15);row=append(row,p.at,p.id)
 row=append(row,string(v.State))
 row=append(row,nilIf(v.Version!=nil,func()any{return int(*v.Version)}))
 row=append(row,nilIf(v.PacketType!=nil,func()any{return int(*v.PacketType)}))
 row=append(row,nilIf(v.BodyLength!=nil,func()any{return int(*v.BodyLength)}))
 row=append(row,v.EAP!=nil)
 row=append(row,nilIf(v.EAP!=nil,func()any{return int((v.EAP).Code)}))
 row=append(row,nilIf(v.EAP!=nil,func()any{return int((v.EAP).Identifier)}))
 row=append(row,nilIf(v.EAP!=nil,func()any{return int((v.EAP).Length)}))
 row=append(row,nilIf(v.EAP!=nil && (v.EAP).Method!=nil,func()any{return int(*(v.EAP).Method)}))
 row=append(row,nilIf(v.EAP!=nil && (v.EAP).ExpandedVendorID!=nil,func()any{return int64(*(v.EAP).ExpandedVendorID)}))
 row=append(row,nilIf(v.EAP!=nil && (v.EAP).ExpandedVendorType!=nil,func()any{return int64(*(v.EAP).ExpandedVendorType)}))
 row=append(row,nilIf(v.EAP!=nil && (v.EAP).IdentityLength!=nil,func()any{return int(*(v.EAP).IdentityLength)}))
 row=append(row,nilIf(v.KeyDescriptorType!=nil,func()any{return int(*v.KeyDescriptorType)}))
 p.add("sensor_observation_eapol",row)

}

func(p *controlProjector) project_radius(v protocol.RADIUS){
 row:=make([]any,0,8);row=append(row,p.at,p.id)
 row=append(row,string(v.State))
 row=append(row,v.Header!=nil)
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).Code)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).Identifier)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).Length)}))
 row=append(row,requiredCount(v.Attributes))
 p.add("sensor_observation_radius",row)
 for i,x:=range v.Attributes{p.project_radius_attributes(x,i)}
}

func(p *controlProjector) project_radius_attributes(v protocol.RADIUSAttribute, o1 int){
 row:=make([]any,0,11);row=append(row,p.at,p.id,o1)
 row=append(row,int(v.Type))
 row=append(row,int(v.Length))
 row=append(row,string(v.State))
 row=append(row,nilIf(v.Text!=nil,func()any{return []byte(*v.Text)}))
 row=append(row,nilIf(v.TextHex!=nil,func()any{return p.hex(*v.TextHex)}))
 row=append(row,nilIf(v.Number!=nil,func()any{return int64(*v.Number)}))
 row=append(row,nilIf(v.Address!=nil,func()any{return p.ip(*v.Address)}))
 row=append(row,nilIf(v.VendorID!=nil,func()any{return int64(*v.VendorID)}))
 p.add("sensor_observation_radius_attributes",row)

}

func(p *controlProjector) project_llmnr(v protocol.LocalName){
 row:=make([]any,0,13);row=append(row,p.at,p.id)
 row=append(row,string(v.Protocol))
 row=append(row,string(v.State))
 row=append(row,v.Header!=nil)
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).ID)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).Flags)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).QuestionCount)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).AnswerCount)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).AuthorityCount)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).AdditionalCount)}))
 row=append(row,len(v.Questions))
 row=append(row,len(v.Records))
 p.add("sensor_observation_llmnr",row)
 for i,x:=range v.Questions{p.project_llmnr_questions(x,i)}
 for i,x:=range v.Records{p.project_llmnr_records(x,i)}
}

func(p *controlProjector) project_llmnr_questions(v protocol.LocalNameQuestion, o1 int){
 row:=make([]any,0,6);row=append(row,p.at,p.id,o1)
 row=append(row,[]byte(v.Name))
 row=append(row,int(v.Type))
 row=append(row,int(v.Class))
 p.add("sensor_observation_llmnr_questions",row)

}

func(p *controlProjector) project_llmnr_records(v protocol.LocalNameRecord, o1 int){
 row:=make([]any,0,13);row=append(row,p.at,p.id,o1)
 row=append(row,string(v.Section))
 row=append(row,[]byte(v.Name))
 row=append(row,int(v.Type))
 row=append(row,int(v.Class))
 row=append(row,int64(v.TTL))
 row=append(row,int(v.Length))
 row=append(row,string(v.State))
 row=append(row,p.ips(v.Addresses,true))
 row=append(row,nilIf(v.Target!=nil,func()any{return []byte(*v.Target)}))
 row=append(row,len(v.NBAddresses))
 p.add("sensor_observation_llmnr_records",row)
 for i,x:=range v.NBAddresses{p.project_llmnr_records_nb_addresses(x,o1,i)}
}

func(p *controlProjector) project_llmnr_records_nb_addresses(v protocol.NBAddress, o1,o2 int){
 row:=make([]any,0,6);row=append(row,p.at,p.id,o1,o2)
 row=append(row,int(v.Flags))
 row=append(row,p.ip(v.IP))
 p.add("sensor_observation_llmnr_records_nb_addresses",row)

}

func(p *controlProjector) project_nbns(v protocol.LocalName){
 row:=make([]any,0,13);row=append(row,p.at,p.id)
 row=append(row,string(v.Protocol))
 row=append(row,string(v.State))
 row=append(row,v.Header!=nil)
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).ID)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).Flags)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).QuestionCount)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).AnswerCount)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).AuthorityCount)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).AdditionalCount)}))
 row=append(row,len(v.Questions))
 row=append(row,len(v.Records))
 p.add("sensor_observation_nbns",row)
 for i,x:=range v.Questions{p.project_nbns_questions(x,i)}
 for i,x:=range v.Records{p.project_nbns_records(x,i)}
}

func(p *controlProjector) project_nbns_questions(v protocol.LocalNameQuestion, o1 int){
 row:=make([]any,0,6);row=append(row,p.at,p.id,o1)
 row=append(row,[]byte(v.Name))
 row=append(row,int(v.Type))
 row=append(row,int(v.Class))
 p.add("sensor_observation_nbns_questions",row)

}

func(p *controlProjector) project_nbns_records(v protocol.LocalNameRecord, o1 int){
 row:=make([]any,0,13);row=append(row,p.at,p.id,o1)
 row=append(row,string(v.Section))
 row=append(row,[]byte(v.Name))
 row=append(row,int(v.Type))
 row=append(row,int(v.Class))
 row=append(row,int64(v.TTL))
 row=append(row,int(v.Length))
 row=append(row,string(v.State))
 row=append(row,p.ips(v.Addresses,true))
 row=append(row,nilIf(v.Target!=nil,func()any{return []byte(*v.Target)}))
 row=append(row,len(v.NBAddresses))
 p.add("sensor_observation_nbns_records",row)
 for i,x:=range v.NBAddresses{p.project_nbns_records_nb_addresses(x,o1,i)}
}

func(p *controlProjector) project_nbns_records_nb_addresses(v protocol.NBAddress, o1,o2 int){
 row:=make([]any,0,6);row=append(row,p.at,p.id,o1,o2)
 row=append(row,int(v.Flags))
 row=append(row,p.ip(v.IP))
 p.add("sensor_observation_nbns_records_nb_addresses",row)

}

func(p *controlProjector) project_eigrp(v protocol.EIGRP){
 row:=make([]any,0,13);row=append(row,p.at,p.id)
 row=append(row,string(v.State))
 row=append(row,v.Header!=nil)
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).Version)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).Opcode)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).Checksum)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int64((v.Header).Flags)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int64((v.Header).Sequence)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int64((v.Header).Acknowledgment)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).VirtualRouterID)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).AutonomousSystem)}))
 row=append(row,requiredCount(v.TLVs))
 p.add("sensor_observation_eigrp",row)
 for i,x:=range v.TLVs{p.project_eigrp_tlvs(x,i)}
}

func(p *controlProjector) project_eigrp_tlvs(v protocol.EIGRPTLV, o1 int){
 row:=make([]any,0,10);row=append(row,p.at,p.id,o1)
 row=append(row,int(v.Type))
 row=append(row,int(v.Length))
 row=append(row,string(v.State))
 row=append(row,optionalBytes(v.MetricCoefficients))
 row=append(row,nilIf(v.HoldSeconds!=nil,func()any{return int(*v.HoldSeconds)}))
 row=append(row,optionalBytes(v.SoftwareVersion))
 row=append(row,nilIf(v.MulticastSequence!=nil,func()any{return int64(*v.MulticastSequence)}))
 p.add("sensor_observation_eigrp_tlvs",row)

}

func(p *controlProjector) project_ospf(v protocol.OSPF){
 row:=make([]any,0,22);row=append(row,p.at,p.id)
 row=append(row,string(v.State))
 row=append(row,v.Header!=nil)
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).Version)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).Type)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).Length)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return p.ip((v.Header).RouterID)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return p.ip((v.Header).AreaID)}))
 row=append(row,nilIf(v.Header!=nil,func()any{return int((v.Header).Checksum)}))
 row=append(row,nilIf(v.Header!=nil && (v.Header).AuthenticationType!=nil,func()any{return int(*(v.Header).AuthenticationType)}))
 row=append(row,nilIf(v.Header!=nil && (v.Header).InstanceID!=nil,func()any{return int(*(v.Header).InstanceID)}))
 row=append(row,v.Hello!=nil)
 row=append(row,nilIf(v.Hello!=nil && (v.Hello).NetworkMask!=nil,func()any{return p.ip(*(v.Hello).NetworkMask)}))
 row=append(row,nilIf(v.Hello!=nil && (v.Hello).InterfaceID!=nil,func()any{return int64(*(v.Hello).InterfaceID)}))
 row=append(row,nilIf(v.Hello!=nil,func()any{return int((v.Hello).HelloInterval)}))
 row=append(row,nilIf(v.Hello!=nil,func()any{return int64((v.Hello).DeadInterval)}))
 row=append(row,nilIf(v.Hello!=nil,func()any{return int64((v.Hello).Options)}))
 row=append(row,nilIf(v.Hello!=nil,func()any{return int((v.Hello).Priority)}))
 row=append(row,nilIf(v.Hello!=nil,func()any{return p.ip((v.Hello).DesignatedRouter)}))
 row=append(row,nilIf(v.Hello!=nil,func()any{return p.ip((v.Hello).BackupDesignatedRouter)}))
 row=append(row,nilIf(v.Hello!=nil,func()any{return p.ips((v.Hello).Neighbors,false)}))
 p.add("sensor_observation_ospf",row)

}

func(p *controlProjector) project_igmp(v protocol.IGMP){
 row:=make([]any,0,11);row=append(row,p.at,p.id)
 row=append(row,string(v.State))
 row=append(row,nilIf(v.Type!=nil,func()any{return int(*v.Type)}))
 row=append(row,nilIf(v.Code!=nil,func()any{return int(*v.Code)}))
 row=append(row,nilIf(v.Checksum!=nil,func()any{return int(*v.Checksum)}))
 row=append(row,nilIf(v.Group!=nil,func()any{return p.ip(*v.Group)}))
 row=append(row,nilIf(v.QueryFlags!=nil,func()any{return int(*v.QueryFlags)}))
 row=append(row,nilIf(v.QueryIntervalCode!=nil,func()any{return int(*v.QueryIntervalCode)}))
 row=append(row,p.ips(v.Sources,true))
 row=append(row,len(v.Groups))
 p.add("sensor_observation_igmp",row)
 for i,x:=range v.Groups{p.project_igmp_groups(x,i)}
}

func(p *controlProjector) project_igmp_groups(v protocol.IGMPGroup, o1 int){
 row:=make([]any,0,7);row=append(row,p.at,p.id,o1)
 row=append(row,int(v.Type))
 row=append(row,p.ip(v.Address))
 row=append(row,int(v.AuxiliaryWords))
 row=append(row,p.ips(v.Sources,false))
 p.add("sensor_observation_igmp_groups",row)

}

func(p *controlProjector) project_lacp(v protocol.SlowProtocol){
 row:=make([]any,0,6);row=append(row,p.at,p.id)
 row=append(row,string(v.State))
 row=append(row,nilIf(v.Subtype!=nil,func()any{return int(*v.Subtype)}))
 row=append(row,nilIf(v.Version!=nil,func()any{return int(*v.Version)}))
 row=append(row,len(v.TLVs))
 p.add("sensor_observation_lacp",row)
 for i,x:=range v.TLVs{p.project_lacp_tlvs(x,i)}
}

func(p *controlProjector) project_lacp_tlvs(v protocol.LACPTLV, o1 int){
 row:=make([]any,0,14);row=append(row,p.at,p.id,o1)
 row=append(row,int(v.Type))
 row=append(row,int(v.Length))
 row=append(row,string(v.State))
 row=append(row,v.Participant!=nil)
 row=append(row,nilIf(v.Participant!=nil,func()any{return int((v.Participant).SystemPriority)}))
 row=append(row,nilIf(v.Participant!=nil,func()any{return p.mac((v.Participant).SystemMAC)}))
 row=append(row,nilIf(v.Participant!=nil,func()any{return int((v.Participant).Key)}))
 row=append(row,nilIf(v.Participant!=nil,func()any{return int((v.Participant).PortPriority)}))
 row=append(row,nilIf(v.Participant!=nil,func()any{return int((v.Participant).Port)}))
 row=append(row,nilIf(v.Participant!=nil,func()any{return int((v.Participant).State)}))
 row=append(row,nilIf(v.CollectorMaxDelay!=nil,func()any{return int(*v.CollectorMaxDelay)}))
 p.add("sensor_observation_lacp_tlvs",row)

}

// CandidateControlColumns returns a defensive copy for catalog checks.
func CandidateControlColumns()map[string][]string{
 m:=make(map[string][]string,len(candidateControlSchema));for k,v:=range candidateControlSchema{m[k]=append([]string(nil),v...)};return m
}
