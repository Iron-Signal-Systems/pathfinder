# Managed sensor data map

This map applies to both deployed sensor profiles. The wire record defines evidence, not inferred ownership or topology. PostgreSQL schema and implementation are authoritative for exact types and conversion semantics.

| Stream / wire schema | Gateway | Pi Zero 2 W | Relational destinations |
| --- | --- | --- | --- |
| observations / 7 | yes | yes | sensor_observation, sensor_dns_question, sensor_dns_record, sensor_enrichment_name, sparse protocol tables below |
| conntrack / 1 | yes | no | sensor_conntrack_event |
| identity / 1 | yes | no | sensor_identity_snapshot, sensor_identity_endpoint |
| health / 2 | yes | yes | sensor_health and typed health children (see dictionary) |
| wifi / 1 | no | yes | sensor_wifi_observation, sensor_wifi_fact, sensor_wifi_suite, sensor_wifi_ie |
| bluetooth_classic / 1 | no | yes | sensor_bt_classic_observation, sensor_bt_classic_fact, sensor_bt_classic_service, sensor_bt_classic_eir |
| bluetooth_le / 1 | no | yes | sensor_ble_observation, sensor_ble_fact, sensor_ble_service, sensor_ble_manufacturer, sensor_ble_ad |

See [canonical wireless data map](WIRELESS-DATA-MAP.md) for exact typed fields. The Pi uses dynamic eligible Ethernet-like interfaces, explicit Wi-Fi cache reads and controller HCI reports. Gateway retains its four-stream configuration.

## Base observation fields

| Wire group | Destination / meaning |
| --- | --- |
| schema_version, sensor_id, timestamp_ns, timestamp_source | batch schema, registered sensor identity, exact observed nanoseconds and source |
| interface, interface_index, captured_length | observation interface context and frame length |
| context | direction, VLAN, zone/network/SVI, offload context |
| ethernet | source/destination MAC, EtherType, frame/LLC metadata |
| ip | source/destination IP, family, protocol |
| tcp, udp, icmp, transport_residual | ports, flags, ICMP type/code and remaining typed transport facts |
| arp | operation, addresses and MAC facts |
| dns | parent summary plus ordered questions and answer/authority/additional rows |
| tls | observed client hello and SNI, not decrypted payload |
| enrichment | ordered source/destination name evidence with source timestamp |
| unknown_text, no_record_text | explicit distinction among literal empty, unknown and absent text |
| control | sparse V7 typed extension below |

See [base projector](../pathfinder-backend/sor/go/sensorsor/project_v6.go), [V7 projector](../pathfinder-backend/sor/go/sensorsor/project_v7.go), [wire record](../pathfinder-framework/go/wire/observationv7/record.go) and [database dictionary](../pathfinder-backend/sor/docs/DB-DATA-DICTIONARY.md) for field types, base/other-stream column details. Batch UUID and source ordinal derive stable observation identity. Repeated children preserve ordinal and multiplicity. Exact source bytes are transport custody until B proof authorizes retirement; relational projection does not retain arbitrary payload.

## V7 control field map

All 34 typed destinations are range-partitioned by observation_at; sparse per-day membership follows the base cohort. Columns below are taken from the exact A COPY roster in project_control_generated.go. Expressions describe the Go source projection, including null/presence and count conversions; v is the typed value at the indicated wire group. B independently decodes source and checks relational rows with the same shared field mapping. This is not a claim of independent mapping implementation.

### `pathfinder.sensor_observation_control`

Wire group: `control`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `frame_state` | `nonempty c.FrameState or NULL` |
| `vlan_count` | `len(c.VLANs)` |
| `fragment_present` | `c.Fragment != nil` |
| `protocol_kind` | `selected protocol kind or NULL` |

### `pathfinder.sensor_observation_vlan_tag`

Wire group: `control.vlans[]`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `ordinal_1` | `o1` |
| `tpid` | `int(v.TPID)` |
| `tci` | `int(v.TCI)` |

### `pathfinder.sensor_observation_fragment`

Wire group: `control.fragment`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `offset_units` | `int(v.OffsetUnits)` |
| `more` | `v.More` |
| `identification` | `int64(v.Identification)` |

### `pathfinder.sensor_observation_stp`

Wire group: `control.spanning_tree`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `encapsulation` | `string(v.Encapsulation)` |
| `state` | `string(v.State)` |
| `header_present` | `v.Header!=nil` |
| `header_protocol_id` | `nilIf(v.Header!=nil,func()any{return int((v.Header).ProtocolID)})` |
| `header_version` | `nilIf(v.Header!=nil,func()any{return int((v.Header).Version)})` |
| `header_type` | `nilIf(v.Header!=nil,func()any{return int((v.Header).Type)})` |
| `configuration_present` | `v.Configuration!=nil` |
| `configuration_flags` | `nilIf(v.Configuration!=nil,func()any{return int((v.Configuration).Flags)})` |
| `configuration_root_priority_system_id` | `nilIf(v.Configuration!=nil,func()any{return int((v.Configuration).Root.PrioritySystemID)})` |
| `configuration_root_mac` | `nilIf(v.Configuration!=nil,func()any{return p.mac((v.Configuration).Root.MAC)})` |
| `configuration_root_path_cost` | `nilIf(v.Configuration!=nil,func()any{return int64((v.Configuration).RootPathCost)})` |
| `configuration_bridge_priority_system_id` | `nilIf(v.Configuration!=nil,func()any{return int((v.Configuration).Bridge.PrioritySystemID)})` |
| `configuration_bridge_mac` | `nilIf(v.Configuration!=nil,func()any{return p.mac((v.Configuration).Bridge.MAC)})` |
| `configuration_port_id` | `nilIf(v.Configuration!=nil,func()any{return int((v.Configuration).PortID)})` |
| `configuration_message_age_256s` | `nilIf(v.Configuration!=nil,func()any{return int((v.Configuration).MessageAge)})` |
| `configuration_max_age_256s` | `nilIf(v.Configuration!=nil,func()any{return int((v.Configuration).MaxAge)})` |
| `configuration_hello_time_256s` | `nilIf(v.Configuration!=nil,func()any{return int((v.Configuration).HelloTime)})` |
| `configuration_forward_delay_256s` | `nilIf(v.Configuration!=nil,func()any{return int((v.Configuration).ForwardDelay)})` |
| `version1_length` | `nilIf(v.Version1Length!=nil,func()any{return int(*v.Version1Length)})` |
| `mstp_present` | `v.MSTP!=nil` |
| `mstp_version3_length` | `nilIf(v.MSTP!=nil,func()any{return int((v.MSTP).Version3Length)})` |
| `mstp_format_selector` | `nilIf(v.MSTP!=nil,func()any{return int((v.MSTP).FormatSelector)})` |
| `mstp_configuration_name_hex` | `nilIf(v.MSTP!=nil,func()any{return p.hex((v.MSTP).ConfigurationNameHex)})` |
| `mstp_revision` | `nilIf(v.MSTP!=nil,func()any{return int((v.MSTP).Revision)})` |
| `mstp_digest_hex` | `nilIf(v.MSTP!=nil,func()any{return p.hex((v.MSTP).DigestHex)})` |
| `mstp_internal_root_path_cost` | `nilIf(v.MSTP!=nil,func()any{return int64((v.MSTP).InternalRootPathCost)})` |
| `mstp_cist_bridge_priority_system_id` | `nilIf(v.MSTP!=nil,func()any{return int((v.MSTP).CISTBridge.PrioritySystemID)})` |
| `mstp_cist_bridge_mac` | `nilIf(v.MSTP!=nil,func()any{return p.mac((v.MSTP).CISTBridge.MAC)})` |
| `mstp_remaining_hops` | `nilIf(v.MSTP!=nil,func()any{return int((v.MSTP).RemainingHops)})` |
| `mstp_instances_count` | `nilIf(v.MSTP!=nil,func()any{return requiredCount((v.MSTP).Instances)})` |
| `originating_vlan` | `nilIf(v.OriginatingVLAN!=nil,func()any{return int(*v.OriginatingVLAN)})` |

### `pathfinder.sensor_observation_stp_mstp_instances`

Wire group: `control.spanning_tree.mstp.instances[]`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `ordinal_1` | `o1` |
| `flags` | `int(v.Flags)` |
| `regional_root_priority_system_id` | `int(v.RegionalRoot.PrioritySystemID)` |
| `regional_root_mac` | `p.mac(v.RegionalRoot.MAC)` |
| `internal_root_path_cost` | `int64(v.InternalRootPathCost)` |
| `bridge_priority` | `int(v.BridgePriority)` |
| `port_priority` | `int(v.PortPriority)` |
| `remaining_hops` | `int(v.RemainingHops)` |

### `pathfinder.sensor_observation_cdp`

Wire group: `control.cdp`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `state` | `string(v.State)` |
| `header_present` | `v.Header!=nil` |
| `header_version` | `nilIf(v.Header!=nil,func()any{return int((v.Header).Version)})` |
| `header_ttl_seconds` | `nilIf(v.Header!=nil,func()any{return int((v.Header).TTLSeconds)})` |
| `header_checksum` | `nilIf(v.Header!=nil,func()any{return int((v.Header).Checksum)})` |
| `tlvs_count` | `requiredCount(v.TLVs)` |

### `pathfinder.sensor_observation_cdp_tlvs`

Wire group: `control.cdp.tlvs[]`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `ordinal_1` | `o1` |
| `type` | `int(v.Type)` |
| `length` | `int(v.Length)` |
| `state` | `string(v.State)` |
| `text` | `nilIf(v.Text!=nil,func()any{return []byte(*v.Text)})` |
| `text_hex` | `nilIf(v.TextHex!=nil,func()any{return p.hex(*v.TextHex)})` |
| `capabilities` | `nilIf(v.Capabilities!=nil,func()any{return int64(*v.Capabilities)})` |
| `native_vlan` | `nilIf(v.NativeVLAN!=nil,func()any{return int(*v.NativeVLAN)})` |
| `duplex` | `nilIf(v.Duplex!=nil,func()any{return int(*v.Duplex)})` |
| `mtu` | `nilIf(v.MTU!=nil,func()any{return int64(*v.MTU)})` |
| `address_count` | `nilIf(v.AddressCount!=nil,func()any{return int64(*v.AddressCount)})` |
| `addresses_count` | `len(v.Addresses)` |

### `pathfinder.sensor_observation_cdp_tlvs_addresses`

Wire group: `control.cdp.tlvs[].addresses[]`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `ordinal_1` | `o1` |
| `ordinal_2` | `o2` |
| `protocol_type` | `int(v.ProtocolType)` |
| `protocol_hex` | `p.hex(v.ProtocolHex)` |
| `address_length` | `int(v.AddressLength)` |
| `ip` | `nilIf(v.IP!=nil,func()any{return p.ip(*v.IP)})` |
| `state` | `string(v.State)` |

### `pathfinder.sensor_observation_lldp`

Wire group: `control.lldp`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `state` | `string(v.State)` |
| `tlvs_count` | `requiredCount(v.TLVs)` |

### `pathfinder.sensor_observation_lldp_tlvs`

Wire group: `control.lldp.tlvs[]`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `ordinal_1` | `o1` |
| `type` | `int(v.Type)` |
| `length` | `int(v.Length)` |
| `state` | `string(v.State)` |
| `identifier_present` | `v.Identifier!=nil` |
| `identifier_subtype` | `nilIf(v.Identifier!=nil,func()any{return int((v.Identifier).Subtype)})` |
| `identifier_value_hex` | `nilIf(v.Identifier!=nil,func()any{return p.hex((v.Identifier).ValueHex)})` |
| `identifier_mac` | `nilIf(v.Identifier!=nil && (v.Identifier).MAC!=nil,func()any{return p.mac(*(v.Identifier).MAC)})` |
| `identifier_ip` | `nilIf(v.Identifier!=nil && (v.Identifier).IP!=nil,func()any{return p.ip(*(v.Identifier).IP)})` |
| `identifier_text` | `nilIf(v.Identifier!=nil && (v.Identifier).Text!=nil,func()any{return []byte(*(v.Identifier).Text)})` |
| `text` | `nilIf(v.Text!=nil,func()any{return []byte(*v.Text)})` |
| `text_hex` | `nilIf(v.TextHex!=nil,func()any{return p.hex(*v.TextHex)})` |
| `ttl_seconds` | `nilIf(v.TTLSeconds!=nil,func()any{return int(*v.TTLSeconds)})` |
| `capabilities_present` | `v.Capabilities!=nil` |
| `capabilities_supported` | `nilIf(v.Capabilities!=nil,func()any{return int((v.Capabilities).Supported)})` |
| `capabilities_enabled` | `nilIf(v.Capabilities!=nil,func()any{return int((v.Capabilities).Enabled)})` |
| `management_present` | `v.Management!=nil` |
| `management_address_family` | `nilIf(v.Management!=nil,func()any{return int((v.Management).AddressFamily)})` |
| `management_address_hex` | `nilIf(v.Management!=nil,func()any{return p.hex((v.Management).AddressHex)})` |
| `management_ip` | `nilIf(v.Management!=nil && (v.Management).IP!=nil,func()any{return p.ip(*(v.Management).IP)})` |
| `management_interface_subtype` | `nilIf(v.Management!=nil,func()any{return int((v.Management).InterfaceSubtype)})` |
| `management_interface_number` | `nilIf(v.Management!=nil,func()any{return int64((v.Management).InterfaceNumber)})` |
| `management_oid_hex` | `nilIf(v.Management!=nil,func()any{return p.hex((v.Management).OIDHex)})` |
| `organization_present` | `v.Organization!=nil` |
| `organization_oui` | `nilIf(v.Organization!=nil,func()any{return int64((v.Organization).OUI)})` |
| `organization_subtype` | `nilIf(v.Organization!=nil,func()any{return int((v.Organization).Subtype)})` |
| `organization_port_vlan` | `nilIf(v.Organization!=nil && (v.Organization).PortVLAN!=nil,func()any{return int(*(v.Organization).PortVLAN)})` |
| `organization_med_capabilities` | `nilIf(v.Organization!=nil && (v.Organization).MEDCapabilities!=nil,func()any{return int(*(v.Organization).MEDCapabilities)})` |
| `organization_med_device_class` | `nilIf(v.Organization!=nil && (v.Organization).MEDDeviceClass!=nil,func()any{return int(*(v.Organization).MEDDeviceClass)})` |
| `organization_med_policy_present` | `nilIf(v.Organization!=nil,func()any{return (v.Organization).MEDPolicy!=nil})` |
| `organization_med_policy_application` | `nilIf(v.Organization!=nil && (v.Organization).MEDPolicy!=nil,func()any{return int(((v.Organization).MEDPolicy).Application)})` |
| `organization_med_policy_unknown` | `nilIf(v.Organization!=nil && (v.Organization).MEDPolicy!=nil,func()any{return ((v.Organization).MEDPolicy).Unknown})` |
| `organization_med_policy_tagged` | `nilIf(v.Organization!=nil && (v.Organization).MEDPolicy!=nil,func()any{return ((v.Organization).MEDPolicy).Tagged})` |
| `organization_med_policy_reserved` | `nilIf(v.Organization!=nil && (v.Organization).MEDPolicy!=nil,func()any{return ((v.Organization).MEDPolicy).Reserved})` |
| `organization_med_policy_vlan` | `nilIf(v.Organization!=nil && (v.Organization).MEDPolicy!=nil,func()any{return int(((v.Organization).MEDPolicy).VLAN)})` |
| `organization_med_policy_priority` | `nilIf(v.Organization!=nil && (v.Organization).MEDPolicy!=nil,func()any{return int(((v.Organization).MEDPolicy).Priority)})` |
| `organization_med_policy_dscp` | `nilIf(v.Organization!=nil && (v.Organization).MEDPolicy!=nil,func()any{return int(((v.Organization).MEDPolicy).DSCP)})` |

### `pathfinder.sensor_observation_dhcp_v4`

Wire group: `control.dhcpv4`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `state` | `string(v.State)` |
| `header_present` | `v.Header!=nil` |
| `header_operation` | `nilIf(v.Header!=nil,func()any{return int((v.Header).Operation)})` |
| `header_hardware_type` | `nilIf(v.Header!=nil,func()any{return int((v.Header).HardwareType)})` |
| `header_hardware_length` | `nilIf(v.Header!=nil,func()any{return int((v.Header).HardwareLength)})` |
| `header_hops` | `nilIf(v.Header!=nil,func()any{return int((v.Header).Hops)})` |
| `header_transaction_id` | `nilIf(v.Header!=nil,func()any{return int64((v.Header).TransactionID)})` |
| `header_seconds` | `nilIf(v.Header!=nil,func()any{return int((v.Header).Seconds)})` |
| `header_flags` | `nilIf(v.Header!=nil,func()any{return int((v.Header).Flags)})` |
| `header_client_ip` | `nilIf(v.Header!=nil,func()any{return p.ip((v.Header).ClientIP)})` |
| `header_your_ip` | `nilIf(v.Header!=nil,func()any{return p.ip((v.Header).YourIP)})` |
| `header_server_ip` | `nilIf(v.Header!=nil,func()any{return p.ip((v.Header).ServerIP)})` |
| `header_relay_ip` | `nilIf(v.Header!=nil,func()any{return p.ip((v.Header).RelayIP)})` |
| `header_hardware_address_hex` | `nilIf(v.Header!=nil,func()any{return p.hex((v.Header).HardwareAddressHex)})` |
| `options_count` | `requiredCount(v.Options)` |

### `pathfinder.sensor_observation_dhcp_v4_options`

Wire group: `control.dhcpv4.options[]`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `ordinal_1` | `o1` |
| `area` | `string(v.Area)` |
| `code` | `int(v.Code)` |
| `length` | `int(v.Length)` |
| `state` | `string(v.State)` |
| `number` | `nilIf(v.Number!=nil,func()any{return int64(*v.Number)})` |
| `addresses` | `p.ips(v.Addresses,true)` |
| `text` | `nilIf(v.Text!=nil,func()any{return []byte(*v.Text)})` |
| `text_hex` | `nilIf(v.TextHex!=nil,func()any{return p.hex(*v.TextHex)})` |
| `identifier_hex` | `nilIf(v.IdentifierHex!=nil,func()any{return p.hex(*v.IdentifierHex)})` |
| `requested_options` | `optionalBytes(v.RequestedOptions)` |

### `pathfinder.sensor_observation_nd`

Wire group: `control.nd`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `state` | `string(v.State)` |
| `type` | `int(v.Type)` |
| `code` | `nilIf(v.Code!=nil,func()any{return int(*v.Code)})` |
| `checksum` | `nilIf(v.Checksum!=nil,func()any{return int(*v.Checksum)})` |
| `reserved` | `nilIf(v.Reserved!=nil,func()any{return int64(*v.Reserved)})` |
| `target` | `nilIf(v.Target!=nil,func()any{return p.ip(*v.Target)})` |
| `destination` | `nilIf(v.Destination!=nil,func()any{return p.ip(*v.Destination)})` |
| `router_present` | `v.Router!=nil` |
| `router_current_hop_limit` | `nilIf(v.Router!=nil,func()any{return int((v.Router).CurrentHopLimit)})` |
| `router_flags` | `nilIf(v.Router!=nil,func()any{return int((v.Router).Flags)})` |
| `router_router_lifetime_seconds` | `nilIf(v.Router!=nil,func()any{return int((v.Router).RouterLifetimeSeconds)})` |
| `router_reachable_time_ms` | `nilIf(v.Router!=nil,func()any{return int64((v.Router).ReachableTimeMS)})` |
| `router_retrans_timer_ms` | `nilIf(v.Router!=nil,func()any{return int64((v.Router).RetransTimerMS)})` |
| `advertisement_flags` | `nilIf(v.AdvertisementFlags!=nil,func()any{return int64(*v.AdvertisementFlags)})` |
| `options_count` | `requiredCount(v.Options)` |

### `pathfinder.sensor_observation_nd_options`

Wire group: `control.nd.options[]`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `ordinal_1` | `o1` |
| `type` | `int(v.Type)` |
| `length_units` | `int(v.LengthUnits)` |
| `state` | `string(v.State)` |
| `link_address_hex` | `nilIf(v.LinkAddressHex!=nil,func()any{return p.hex(*v.LinkAddressHex)})` |
| `prefix` | `nilIf(v.Prefix!=nil,func()any{return p.ip(*v.Prefix)})` |
| `prefix_length` | `nilIf(v.PrefixLength!=nil,func()any{return int(*v.PrefixLength)})` |
| `flags` | `nilIf(v.Flags!=nil,func()any{return int(*v.Flags)})` |
| `valid_lifetime` | `nilIf(v.ValidLifetime!=nil,func()any{return int64(*v.ValidLifetime)})` |
| `preferred_lifetime` | `nilIf(v.PreferredLifetime!=nil,func()any{return int64(*v.PreferredLifetime)})` |
| `lifetime` | `nilIf(v.Lifetime!=nil,func()any{return int64(*v.Lifetime)})` |
| `mtu` | `nilIf(v.MTU!=nil,func()any{return int64(*v.MTU)})` |
| `addresses` | `p.ips(v.Addresses,true)` |
| `names` | `textBytes(v.Names,true)` |

### `pathfinder.sensor_observation_eapol`

Wire group: `control.eapol`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `state` | `string(v.State)` |
| `version` | `nilIf(v.Version!=nil,func()any{return int(*v.Version)})` |
| `packet_type` | `nilIf(v.PacketType!=nil,func()any{return int(*v.PacketType)})` |
| `body_length` | `nilIf(v.BodyLength!=nil,func()any{return int(*v.BodyLength)})` |
| `eap_present` | `v.EAP!=nil` |
| `eap_code` | `nilIf(v.EAP!=nil,func()any{return int((v.EAP).Code)})` |
| `eap_identifier` | `nilIf(v.EAP!=nil,func()any{return int((v.EAP).Identifier)})` |
| `eap_length` | `nilIf(v.EAP!=nil,func()any{return int((v.EAP).Length)})` |
| `eap_method` | `nilIf(v.EAP!=nil && (v.EAP).Method!=nil,func()any{return int(*(v.EAP).Method)})` |
| `eap_expanded_vendor_id` | `nilIf(v.EAP!=nil && (v.EAP).ExpandedVendorID!=nil,func()any{return int64(*(v.EAP).ExpandedVendorID)})` |
| `eap_expanded_vendor_type` | `nilIf(v.EAP!=nil && (v.EAP).ExpandedVendorType!=nil,func()any{return int64(*(v.EAP).ExpandedVendorType)})` |
| `eap_identity_length` | `nilIf(v.EAP!=nil && (v.EAP).IdentityLength!=nil,func()any{return int(*(v.EAP).IdentityLength)})` |
| `key_descriptor_type` | `nilIf(v.KeyDescriptorType!=nil,func()any{return int(*v.KeyDescriptorType)})` |

### `pathfinder.sensor_observation_radius`

Wire group: `control.radius`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `state` | `string(v.State)` |
| `header_present` | `v.Header!=nil` |
| `header_code` | `nilIf(v.Header!=nil,func()any{return int((v.Header).Code)})` |
| `header_identifier` | `nilIf(v.Header!=nil,func()any{return int((v.Header).Identifier)})` |
| `header_length` | `nilIf(v.Header!=nil,func()any{return int((v.Header).Length)})` |
| `attributes_count` | `requiredCount(v.Attributes)` |

### `pathfinder.sensor_observation_radius_attributes`

Wire group: `control.radius.attributes[]`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `ordinal_1` | `o1` |
| `type` | `int(v.Type)` |
| `length` | `int(v.Length)` |
| `state` | `string(v.State)` |
| `text` | `nilIf(v.Text!=nil,func()any{return []byte(*v.Text)})` |
| `text_hex` | `nilIf(v.TextHex!=nil,func()any{return p.hex(*v.TextHex)})` |
| `number` | `nilIf(v.Number!=nil,func()any{return int64(*v.Number)})` |
| `address` | `nilIf(v.Address!=nil,func()any{return p.ip(*v.Address)})` |
| `vendor_id` | `nilIf(v.VendorID!=nil,func()any{return int64(*v.VendorID)})` |

### `pathfinder.sensor_observation_llmnr`

Wire group: `control.local_name (protocol llmnr)`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `protocol` | `string(v.Protocol)` |
| `state` | `string(v.State)` |
| `header_present` | `v.Header!=nil` |
| `header_id` | `nilIf(v.Header!=nil,func()any{return int((v.Header).ID)})` |
| `header_flags` | `nilIf(v.Header!=nil,func()any{return int((v.Header).Flags)})` |
| `header_question_count` | `nilIf(v.Header!=nil,func()any{return int((v.Header).QuestionCount)})` |
| `header_answer_count` | `nilIf(v.Header!=nil,func()any{return int((v.Header).AnswerCount)})` |
| `header_authority_count` | `nilIf(v.Header!=nil,func()any{return int((v.Header).AuthorityCount)})` |
| `header_additional_count` | `nilIf(v.Header!=nil,func()any{return int((v.Header).AdditionalCount)})` |
| `questions_count` | `len(v.Questions)` |
| `records_count` | `len(v.Records)` |

### `pathfinder.sensor_observation_llmnr_questions`

Wire group: `control.local_name.questions[] (llmnr)`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `ordinal_1` | `o1` |
| `name` | `[]byte(v.Name)` |
| `type` | `int(v.Type)` |
| `class` | `int(v.Class)` |

### `pathfinder.sensor_observation_llmnr_records`

Wire group: `control.local_name.records[] (llmnr)`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `ordinal_1` | `o1` |
| `section` | `string(v.Section)` |
| `name` | `[]byte(v.Name)` |
| `type` | `int(v.Type)` |
| `class` | `int(v.Class)` |
| `ttl` | `int64(v.TTL)` |
| `length` | `int(v.Length)` |
| `state` | `string(v.State)` |
| `addresses` | `p.ips(v.Addresses,true)` |
| `target` | `nilIf(v.Target!=nil,func()any{return []byte(*v.Target)})` |
| `nb_addresses_count` | `len(v.NBAddresses)` |

### `pathfinder.sensor_observation_llmnr_records_nb_addresses`

Wire group: `control.local_name.records[].nb_addresses[] (llmnr)`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `ordinal_1` | `o1` |
| `ordinal_2` | `o2` |
| `flags` | `int(v.Flags)` |
| `ip` | `p.ip(v.IP)` |

### `pathfinder.sensor_observation_nbns`

Wire group: `control.local_name (protocol nbns)`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `protocol` | `string(v.Protocol)` |
| `state` | `string(v.State)` |
| `header_present` | `v.Header!=nil` |
| `header_id` | `nilIf(v.Header!=nil,func()any{return int((v.Header).ID)})` |
| `header_flags` | `nilIf(v.Header!=nil,func()any{return int((v.Header).Flags)})` |
| `header_question_count` | `nilIf(v.Header!=nil,func()any{return int((v.Header).QuestionCount)})` |
| `header_answer_count` | `nilIf(v.Header!=nil,func()any{return int((v.Header).AnswerCount)})` |
| `header_authority_count` | `nilIf(v.Header!=nil,func()any{return int((v.Header).AuthorityCount)})` |
| `header_additional_count` | `nilIf(v.Header!=nil,func()any{return int((v.Header).AdditionalCount)})` |
| `questions_count` | `len(v.Questions)` |
| `records_count` | `len(v.Records)` |

### `pathfinder.sensor_observation_nbns_questions`

Wire group: `control.local_name.questions[] (nbns)`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `ordinal_1` | `o1` |
| `name` | `[]byte(v.Name)` |
| `type` | `int(v.Type)` |
| `class` | `int(v.Class)` |

### `pathfinder.sensor_observation_nbns_records`

Wire group: `control.local_name.records[] (nbns)`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `ordinal_1` | `o1` |
| `section` | `string(v.Section)` |
| `name` | `[]byte(v.Name)` |
| `type` | `int(v.Type)` |
| `class` | `int(v.Class)` |
| `ttl` | `int64(v.TTL)` |
| `length` | `int(v.Length)` |
| `state` | `string(v.State)` |
| `addresses` | `p.ips(v.Addresses,true)` |
| `target` | `nilIf(v.Target!=nil,func()any{return []byte(*v.Target)})` |
| `nb_addresses_count` | `len(v.NBAddresses)` |

### `pathfinder.sensor_observation_nbns_records_nb_addresses`

Wire group: `control.local_name.records[].nb_addresses[] (nbns)`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `ordinal_1` | `o1` |
| `ordinal_2` | `o2` |
| `flags` | `int(v.Flags)` |
| `ip` | `p.ip(v.IP)` |

### `pathfinder.sensor_observation_eigrp`

Wire group: `control.eigrp`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `state` | `string(v.State)` |
| `header_present` | `v.Header!=nil` |
| `header_version` | `nilIf(v.Header!=nil,func()any{return int((v.Header).Version)})` |
| `header_opcode` | `nilIf(v.Header!=nil,func()any{return int((v.Header).Opcode)})` |
| `header_checksum` | `nilIf(v.Header!=nil,func()any{return int((v.Header).Checksum)})` |
| `header_flags` | `nilIf(v.Header!=nil,func()any{return int64((v.Header).Flags)})` |
| `header_sequence` | `nilIf(v.Header!=nil,func()any{return int64((v.Header).Sequence)})` |
| `header_acknowledgment` | `nilIf(v.Header!=nil,func()any{return int64((v.Header).Acknowledgment)})` |
| `header_virtual_router_id` | `nilIf(v.Header!=nil,func()any{return int((v.Header).VirtualRouterID)})` |
| `header_autonomous_system` | `nilIf(v.Header!=nil,func()any{return int((v.Header).AutonomousSystem)})` |
| `tlvs_count` | `requiredCount(v.TLVs)` |

### `pathfinder.sensor_observation_eigrp_tlvs`

Wire group: `control.eigrp.tlvs[]`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `ordinal_1` | `o1` |
| `type` | `int(v.Type)` |
| `length` | `int(v.Length)` |
| `state` | `string(v.State)` |
| `metric_coefficients` | `optionalBytes(v.MetricCoefficients)` |
| `hold_seconds` | `nilIf(v.HoldSeconds!=nil,func()any{return int(*v.HoldSeconds)})` |
| `software_version` | `optionalBytes(v.SoftwareVersion)` |
| `multicast_sequence` | `nilIf(v.MulticastSequence!=nil,func()any{return int64(*v.MulticastSequence)})` |

### `pathfinder.sensor_observation_ospf`

Wire group: `control.ospf`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `state` | `string(v.State)` |
| `header_present` | `v.Header!=nil` |
| `header_version` | `nilIf(v.Header!=nil,func()any{return int((v.Header).Version)})` |
| `header_type` | `nilIf(v.Header!=nil,func()any{return int((v.Header).Type)})` |
| `header_length` | `nilIf(v.Header!=nil,func()any{return int((v.Header).Length)})` |
| `header_router_id` | `nilIf(v.Header!=nil,func()any{return p.ip((v.Header).RouterID)})` |
| `header_area_id` | `nilIf(v.Header!=nil,func()any{return p.ip((v.Header).AreaID)})` |
| `header_checksum` | `nilIf(v.Header!=nil,func()any{return int((v.Header).Checksum)})` |
| `header_authentication_type` | `nilIf(v.Header!=nil && (v.Header).AuthenticationType!=nil,func()any{return int(*(v.Header).AuthenticationType)})` |
| `header_instance_id` | `nilIf(v.Header!=nil && (v.Header).InstanceID!=nil,func()any{return int(*(v.Header).InstanceID)})` |
| `hello_present` | `v.Hello!=nil` |
| `hello_network_mask` | `nilIf(v.Hello!=nil && (v.Hello).NetworkMask!=nil,func()any{return p.ip(*(v.Hello).NetworkMask)})` |
| `hello_interface_id` | `nilIf(v.Hello!=nil && (v.Hello).InterfaceID!=nil,func()any{return int64(*(v.Hello).InterfaceID)})` |
| `hello_hello_interval` | `nilIf(v.Hello!=nil,func()any{return int((v.Hello).HelloInterval)})` |
| `hello_dead_interval` | `nilIf(v.Hello!=nil,func()any{return int64((v.Hello).DeadInterval)})` |
| `hello_options` | `nilIf(v.Hello!=nil,func()any{return int64((v.Hello).Options)})` |
| `hello_priority` | `nilIf(v.Hello!=nil,func()any{return int((v.Hello).Priority)})` |
| `hello_designated_router` | `nilIf(v.Hello!=nil,func()any{return p.ip((v.Hello).DesignatedRouter)})` |
| `hello_backup_designated_router` | `nilIf(v.Hello!=nil,func()any{return p.ip((v.Hello).BackupDesignatedRouter)})` |
| `hello_neighbors` | `nilIf(v.Hello!=nil,func()any{return p.ips((v.Hello).Neighbors,false)})` |

### `pathfinder.sensor_observation_igmp`

Wire group: `control.igmp`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `state` | `string(v.State)` |
| `type` | `nilIf(v.Type!=nil,func()any{return int(*v.Type)})` |
| `code` | `nilIf(v.Code!=nil,func()any{return int(*v.Code)})` |
| `checksum` | `nilIf(v.Checksum!=nil,func()any{return int(*v.Checksum)})` |
| `group_address` | `nilIf(v.Group!=nil,func()any{return p.ip(*v.Group)})` |
| `query_flags` | `nilIf(v.QueryFlags!=nil,func()any{return int(*v.QueryFlags)})` |
| `query_interval_code` | `nilIf(v.QueryIntervalCode!=nil,func()any{return int(*v.QueryIntervalCode)})` |
| `sources` | `p.ips(v.Sources,true)` |
| `groups_count` | `len(v.Groups)` |

### `pathfinder.sensor_observation_igmp_groups`

Wire group: `control.igmp.groups[]`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `ordinal_1` | `o1` |
| `type` | `int(v.Type)` |
| `address` | `p.ip(v.Address)` |
| `auxiliary_words` | `int(v.AuxiliaryWords)` |
| `sources` | `p.ips(v.Sources,false)` |

### `pathfinder.sensor_observation_lacp`

Wire group: `control.slow_protocol`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `state` | `string(v.State)` |
| `subtype` | `nilIf(v.Subtype!=nil,func()any{return int(*v.Subtype)})` |
| `version` | `nilIf(v.Version!=nil,func()any{return int(*v.Version)})` |
| `tlvs_count` | `len(v.TLVs)` |

### `pathfinder.sensor_observation_lacp_tlvs`

Wire group: `control.slow_protocol.tlvs[]`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `ordinal_1` | `o1` |
| `type` | `int(v.Type)` |
| `length` | `int(v.Length)` |
| `state` | `string(v.State)` |
| `participant_present` | `v.Participant!=nil` |
| `participant_system_priority` | `nilIf(v.Participant!=nil,func()any{return int((v.Participant).SystemPriority)})` |
| `participant_system_mac` | `nilIf(v.Participant!=nil,func()any{return p.mac((v.Participant).SystemMAC)})` |
| `participant_key` | `nilIf(v.Participant!=nil,func()any{return int((v.Participant).Key)})` |
| `participant_port_priority` | `nilIf(v.Participant!=nil,func()any{return int((v.Participant).PortPriority)})` |
| `participant_port` | `nilIf(v.Participant!=nil,func()any{return int((v.Participant).Port)})` |
| `participant_state` | `nilIf(v.Participant!=nil,func()any{return int((v.Participant).State)})` |
| `collector_max_delay` | `nilIf(v.CollectorMaxDelay!=nil,func()any{return int(*v.CollectorMaxDelay)})` |

### `pathfinder.sensor_observation_dhcp_v6`

Wire group: `control.dhcpv6 (recursive messages)`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `message_ordinal` | `message traversal ordinal` |
| `parent_message_ordinal` | `parentMessage` |
| `parent_option_ordinal` | `parentOption` |
| `state` | `string(v.State)` |
| `message_type` | `intPtr(v.MessageType)` |
| `transaction_id` | `intPtr(v.TransactionID)` |
| `relay_present` | `v.Relay != nil` |
| `relay_hop_count` | `relay HopCount or NULL` |
| `relay_link_address` | `relay LinkAddress or NULL` |
| `relay_peer_address` | `relay PeerAddress or NULL` |
| `option_count` | `requiredCount(v.Options)` |

### `pathfinder.sensor_observation_dhcp_v6_option`

Wire group: `control.dhcpv6.options[] (recursive options)`.

| SQL column | Source / projection |
| --- | --- |
| `observation_at` | `p.at` |
| `observation_id` | `p.id` |
| `message_ordinal` | `message ordinal` |
| `option_ordinal` | `option traversal ordinal` |
| `parent_option_ordinal` | `parent option ordinal` |
| `sibling_ordinal` | `sibling ordinal` |
| `code` | `int(x.Code)` |
| `length` | `int(x.Length)` |
| `state` | `string(x.State)` |
| `identifier_hex` | `decoded IdentifierHex or NULL` |
| `iaid` | `intPtr(x.IAID)` |
| `t1` | `intPtr(x.T1)` |
| `t2` | `intPtr(x.T2)` |
| `preferred_lifetime` | `intPtr(x.PreferredLifetime)` |
| `valid_lifetime` | `intPtr(x.ValidLifetime)` |
| `prefix_length` | `intPtr(x.PrefixLength)` |
| `addresses` | `p.ips(x.Addresses,true)` |
| `status_code` | `intPtr(x.StatusCode)` |
| `requested_options` | `uint16Array(x.RequestedOptions)` |
| `child_count` | `len(x.Children)` |
| `relay_message_present` | `x.RelayMessage != nil` |

## Retention and proof

Receiver verifies identity/schema, holds original custody, A commits typed evidence and completion, B independently reads and compares records, receiver retires originals only on matched proof. Correlation currently projects DNS A/AAAA and TLS SNI relationships; presence of other protocol evidence does not mean derived relationships are implemented. The SoR maintains daily base and sparse control cohorts on FAST/WARM/COLD. See [retention](../pathfinder-backend/docs/OBSERVATION-RETENTION.md).
