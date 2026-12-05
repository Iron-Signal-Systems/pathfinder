// Package sensorsor projects validated immutable sensor JSONL evidence into the
// relational SoR schema. It does not authenticate a sensor or acknowledge custody.
package sensorsor

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"time"
)

type Columns struct {
	Table string
	Names []string
	Rows  [][]string
	NativeRows [][]any `json:"-"`
}
type Evidence struct {
	Tables      map[string]*Columns
	First, Last time.Time
	Count       int
	native bool
    relational bool
    borrowedRaw bool
    ipCache map[string]netip.Addr
    macCache map[string]net.HardwareAddr
}
type Context struct {
	SensorUUID, BatchUUID string
	StartOrdinal          int
}

var Schema = map[string][]string{
	"sensor_observation":       {"observed_at", "observation_id", "sensor_id", "batch_id", "record_ordinal", "segment_record_ordinal", "observed_at_ns", "timestamp_source", "interface_name", "interface_index", "direction", "vlan_id", "zone", "network_name", "svi", "network_family", "protocol", "source_ip", "destination_ip", "source_port", "destination_port", "source_mac", "destination_mac", "ethertype", "captured_length", "dns_message_type", "dns_query_name", "dns_query_type", "tls_client_hello_observed", "tls_sni", "arp_operation", "kernel_offload_suspected", "raw_record"},
	"sensor_dns_question":      {"observation_at", "observation_id", "question_ordinal", "question_name", "question_type"},
	"sensor_dns_record":        {"observation_at", "observation_id", "section", "record_ordinal", "name", "record_type", "record_class", "ttl_seconds", "value", "raw_record"},
	"sensor_conntrack_event":   {"observed_at", "event_id", "sensor_id", "batch_id", "record_ordinal", "segment_record_ordinal", "observed_at_ns", "timestamp_source", "conntrack_id", "event_type", "original_family", "original_protocol", "original_source_ip", "original_destination_ip", "original_source_port", "original_destination_port", "reply_family", "reply_protocol", "reply_source_ip", "reply_destination_ip", "reply_source_port", "reply_destination_port", "source_nat", "destination_nat", "tcp_state", "assured", "confirmed", "seen_reply", "dying", "offload", "hardware_offload", "timeout_seconds", "conntrack_status", "mark", "original_counters_present", "original_packets", "original_bytes", "reply_counters_present", "reply_packets", "reply_bytes", "raw_record"},
	"sensor_identity_snapshot": {"snapshot_id", "sensor_id", "batch_id", "record_ordinal", "segment_record_ordinal", "observed_at", "observed_at_ns", "expected_interval_seconds", "identity_source", "identity_source_path", "raw_record"},
	"sensor_identity_endpoint": {"snapshot_id", "endpoint_ordinal", "ip", "mac", "hostname", "fqdn", "lease_expires_at", "raw_endpoint"},
	"sensor_health":            {"health_id", "sensor_id", "batch_id", "record_ordinal", "segment_record_ordinal", "observed_at", "observed_at_ns", "capture_started_at", "expected_interval_seconds", "final", "observations_written", "observations_discarded", "capture_write_failures", "conntrack_enabled", "conntrack_events_received", "conntrack_receive_overruns", "raw_record"},
}

func ID(parts ...string) string {
    // Common deterministic IDs fit in a stack buffer. Preserve the exact
    // historical NUL-delimited preimage and UUID version/variant bits.
    var scratch [256]byte
    raw:=scratch[:0]
    for i,p:=range parts{if i>0{raw=append(raw,0)};raw=append(raw,p...)}
    return digestID(sha256.Sum256(raw))
}

func digestID(d [32]byte)string{
    d[6]=(d[6]&0x0f)|0x40
    d[8]=(d[8]&0x3f)|0x80
    var out [36]byte
    hex.Encode(out[0:8],d[0:4]);out[8]='-'
    hex.Encode(out[9:13],d[4:6]);out[13]='-'
    hex.Encode(out[14:18],d[6:8]);out[18]='-'
    hex.Encode(out[19:23],d[8:10]);out[23]='-'
    hex.Encode(out[24:36],d[10:16])
    return string(out[:])
}

func sourceRecordID(batch string,ordinal int)string{
    var scratch [128]byte
    raw:=append(scratch[:0],"sensor-source-record-v1\x00"...)
    raw=append(raw,batch...)
    raw=append(raw,0)
    raw=strconv.AppendInt(raw,int64(ordinal),10)
    return digestID(sha256.Sum256(raw))
}

func New() *Evidence { return &Evidence{Tables: map[string]*Columns{}} }
// NewNative is local, in-process evidence only; it must not be serialized
// through the historical JSON/CSV handoff.
func NewNative() *Evidence { return &Evidence{Tables:map[string]*Columns{},native:true} }
// NewNativeBorrowedRaw is only for an exclusively owned immutable source
// buffer. Native raw cells retain slices of that buffer until SQL finishes.
// The caller must not mutate or reuse the bytes while evidence is live.
func NewNativeBorrowedRaw() *Evidence{return &Evidence{Tables:map[string]*Columns{},native:true,borrowedRaw:true}}
func NewRelationalNative() *Evidence { return &Evidence{Tables:map[string]*Columns{},native:true,relational:true} }
func(e *Evidence) IsRelational()bool{return e!=nil&&e.relational}
func(e *Evidence) IsNative()bool{return e!=nil&&e.native}
// Prevent accidental lossy serialization of native rows. Legacy Evidence
// still uses exactly the existing JSON structure.
func(e *Evidence) MarshalJSON()([]byte,error){
    if e.IsNative(){return nil,fmt.Errorf("native evidence cannot be serialized")}
    type legacyEvidence Evidence
    return json.Marshal((*legacyEvidence)(e))
}
func(e *Evidence) rawCell(raw []byte)any{
    if e.relational{return nil}
    if e.borrowedRaw{return json.RawMessage(raw)}
    if e.native{return json.RawMessage(append([]byte(nil),raw...))}
    return string(raw)
}
func(c *Columns) RowCount()int{if c==nil{return 0};if c.NativeRows!=nil{return len(c.NativeRows)};return len(c.Rows)}
func (e *Evidence) add(table string, row ...any) error {
    names:=Schema[table]
    if e.relational {
        var err error
        names,row,err=relationalCells(table,row)
        if err!=nil{return err}
    }
    if len(row)!=len(names)||len(names)==0{return fmt.Errorf("%s projection fields=%d want=%d",table,len(row),len(names))}
    dest:=e.Tables[table]
    if dest==nil{dest=&Columns{Table:table,Names:names};e.Tables[table]=dest}
    if e.native{dest.NativeRows=append(dest.NativeRows,row);return nil}
    rendered:=make([]string,len(row))
    for i,v:=range row{
        s,err:=legacyProjectionCell(v);if err!=nil{return err};rendered[i]=s
    }
    dest.Rows=append(dest.Rows,rendered)
    return nil
}
func legacyProjectionCell(v any)(string,error){
    switch x:=v.(type){
    case nil:return "\\N",nil
    case string:return x,nil
    case int:return strconv.Itoa(x),nil
    case int64:return strconv.FormatInt(x,10),nil
    case uint64:return strconv.FormatUint(x,10),nil
    case bool:return b(x),nil
    case time.Time:return x.UTC().Format(time.RFC3339Nano),nil
    case netip.Addr:return x.String(),nil
    case net.HardwareAddr:return x.String(),nil
    case json.RawMessage:return string(x),nil
    default:return "",fmt.Errorf("unsupported projected cell %T",v)
    }
}
func projectIP(s string)(any,error){
    if null(s)=="\\N"{return nil,nil}
    ip,err:=netip.ParseAddr(s)
    if err!=nil{return nil,fmt.Errorf("invalid IP %q: %w",s,err)}
    return ip,nil
}
func projectMAC(s string)(any,error){
    if null(s)=="\\N"{return nil,nil}
    mac,err:=net.ParseMAC(s)
    if err!=nil{return nil,fmt.Errorf("invalid MAC %q: %w",s,err)}
    if len(mac)!=6{return nil,fmt.Errorf("macaddr requires 6 bytes")}
    return mac,nil
}
// Native evidence owns a bounded per-original endpoint cache. Never
// cache malformed inputs or unbounded high-cardinality data. Shared MAC
// slices are immutable until the SQL ownership boundary drains.
func(e *Evidence) projectIP(s string)(any,error){
    if !e.native{return projectIP(s)}
    if v,ok:=e.ipCache[s];ok{return v,nil}
    v,err:=projectIP(s)
    if err==nil&&v!=nil&&len(e.ipCache)<512{
        if e.ipCache==nil{e.ipCache=make(map[string]netip.Addr)}
        e.ipCache[s]=v.(netip.Addr)
    }
    return v,err
}
func(e *Evidence) projectMAC(s string)(any,error){
    if !e.native{return projectMAC(s)}
    if v,ok:=e.macCache[s];ok{return v,nil}
    v,err:=projectMAC(s)
    if err==nil&&v!=nil&&len(e.macCache)<256{
        if e.macCache==nil{e.macCache=make(map[string]net.HardwareAddr)}
        e.macCache[s]=v.(net.HardwareAddr)
    }
    return v,err
}

func projectOptionalTime(s string)(any,error){
    if null(s)=="\\N"{return nil,nil}
    t,err:=time.Parse(time.RFC3339Nano,s)
    if err!=nil{return nil,err};return t.UTC(),nil
}
func projectPort(proto string,p int)any{
    if p==0&&proto!="tcp"&&proto!="udp"{return nil};return p
}
func null(s string) string {
	if s == "" || s == "no_record" || s == "not_known" {
		return "\\N"
	}
	return s
}
// Preserve required source sentinels rather than inserting NULL into mandatory text fields.
func requiredText(s string) string {
	if s == "" {
		return "not_known"
	}
	return s
}
func num(v interface{}) string {
	if v == nil {
		return "\\N"
	}
	return fmt.Sprint(v)
}
func b(v bool) string {
	if v {
		return "t"
	}
	return "f"
}
func int64s(n int64) string { return strconv.FormatInt(n, 10) }
func optionalPort(proto string, p int) string {
	if p == 0 && proto != "tcp" && proto != "udp" {
		return "\\N"
	}
	return strconv.Itoa(p)
}
func validIP(s string) (string, error) {
	if null(s) == "\\N" {
		return "\\N", nil
	}
	ip, err := netip.ParseAddr(s)
	if err != nil {
		return "", fmt.Errorf("invalid IP %q: %w", s, err)
	}
	return ip.String(), nil
}
func validMAC(s string) (string, error) {
	if null(s) == "\\N" {
		return "\\N", nil
	}
	mac, err := net.ParseMAC(s)
	if err != nil {
		return "", fmt.Errorf("invalid MAC %q: %w", s, err)
	}
	if len(mac) != 6 {
		return "", fmt.Errorf("macaddr requires 6 bytes")
	}
	return mac.String(), nil
}
func optionalTime(s string) (string, error) {
	if null(s) == "\\N" {
		return "\\N", nil
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return "", err
	}
	return t.UTC().Format(time.RFC3339Nano), nil
}
func timestamp(s string) (time.Time, string, error) {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil || t.IsZero() {
		return time.Time{}, "", fmt.Errorf("invalid observed_at %q", s)
	}
	return t, t.UTC().Format(time.RFC3339Nano), nil
}
type projectionHeader struct {
	SchemaVersion string `json:"schema_version"`
	RecordType string `json:"record_type"`
	ObservedAt string `json:"observed_at"`
	TimestampSource string `json:"timestamp_source"`
}

func (e *Evidence) Append(stream string, ctx Context, segmentOrdinal int64, raw []byte) error {
    return e.appendRecord(stream,ctx,segmentOrdinal,raw,"",false)
}

// AppendValidatedNative combines the native projection decode with wire
// validation. Legacy entry points and receiver custody validation are unchanged.
func (e *Evidence) AppendValidatedNative(stream string, ctx Context, segmentOrdinal int64, raw []byte, expectedSensor string)error{
    if !e.IsNative(){return fmt.Errorf("validated native projection requires native evidence")}
    return e.appendRecord(stream,ctx,segmentOrdinal,raw,expectedSensor,true)
}

func (e *Evidence) appendRecord(stream string, ctx Context, segmentOrdinal int64, raw []byte, expectedSensor string,validate bool) error {
	ordinal := ctx.StartOrdinal + e.Count
	if ordinal < 1 || segmentOrdinal < 1 {
		return fmt.Errorf("invalid source ordinals")
	}
	// The typed family decode also carries the common source header.
	// Avoid a separate full JSON scan just to obtain two fields.
	commonFields := func(base projectionHeader) (time.Time, time.Time, string, int, int64, []any, error) {
		observed, err := time.Parse(time.RFC3339Nano,base.ObservedAt)
		at:=observed.UTC()
		if err != nil || observed.IsZero() { return time.Time{}, time.Time{}, "", 0, 0, nil, fmt.Errorf("invalid observed_at %q",base.ObservedAt) }
		if e.Count == 0 || observed.Before(e.First) { e.First = observed }
		if e.Count == 0 || observed.After(e.Last) { e.Last = observed }
		order := ordinal
		id := sourceRecordID(ctx.BatchUUID,order)
		segOrd := segmentOrdinal
		common := make([]any,8,34)
		copy(common,[]any{at,id,ctx.SensorUUID,ctx.BatchUUID,order,segOrd,observed.UnixNano(),requiredText(base.TimestampSource)})
		return observed, at, id, order, segOrd, common, nil
	}
	switch stream {
	case "observations":
		var r struct {
			projectionHeader
			SensorID string `json:"sensor_id"`
			Context  struct {
				Direction              string `json:"direction"`
				VLANID                 int    `json:"vlan_id"`
				Zone                   string `json:"zone"`
				NetworkName            string `json:"network_name"`
				SVI                    string `json:"svi"`
				KernelOffloadSuspected bool   `json:"kernel_offload_suspected"`
			} `json:"context"`
			Observed struct {
				Interface      string `json:"interface"`
				InterfaceIndex int    `json:"interface_index"`
				CapturedLength int    `json:"captured_length"`
				Network        struct {
					Family        string `json:"family"`
					Protocol      string `json:"protocol"`
					SourceIP      string `json:"source_ip"`
					DestinationIP string `json:"destination_ip"`
				} `json:"network"`
				Transport struct {
					SourcePort      int `json:"source_port"`
					DestinationPort int `json:"destination_port"`
				} `json:"transport"`
				Ethernet struct {
					SourceMAC      string `json:"source_mac"`
					DestinationMAC string `json:"destination_mac"`
					EtherType      string `json:"ethertype"`
				} `json:"ethernet"`
				TLS struct {
					ClientHelloObserved bool   `json:"client_hello_observed"`
					SNI                 string `json:"sni"`
				} `json:"tls"`
				DNS struct {
					MessageType string `json:"message_type"`
					QueryName   string `json:"query_name"`
					QueryType   string `json:"query_type"`
					Questions   []struct {
						Name string `json:"name"`
						Type string `json:"type"`
					} `json:"questions"`
					Answers     []json.RawMessage `json:"answers"`
					Authorities []json.RawMessage `json:"authorities"`
					Additionals []json.RawMessage `json:"additionals"`
				} `json:"dns"`
				ARP struct {
					Operation string `json:"operation"`
				} `json:"arp"`
			} `json:"observed"`
		}
		if err := json.Unmarshal(raw, &r); err != nil {
			return err
		}
		if validate {if err:=validateNativeEnvelope(stream,raw,expectedSensor,r.projectionHeader,r.SensorID,"");err!=nil{return err}}
		_, at, id, _, _, common, err := commonFields(r.projectionHeader)
		if err != nil { return err }
		o := r.Observed
		c := r.Context
		n := o.Network
		sip, err := e.projectIP(n.SourceIP)
		if err != nil {
			return err
		}
		dip, err := e.projectIP(n.DestinationIP)
		if err != nil {
			return err
		}
		sm, err := e.projectMAC(o.Ethernet.SourceMAC)
		if err != nil {
			return err
		}
		dm, err := e.projectMAC(o.Ethernet.DestinationMAC)
		if err != nil {
			return err
		}
		row := append(common,
			requiredText(o.Interface), o.InterfaceIndex, null(c.Direction), c.VLANID, null(c.Zone), null(c.NetworkName), null(c.SVI),
			null(n.Family), null(n.Protocol), sip, dip, projectPort(n.Protocol, o.Transport.SourcePort), projectPort(n.Protocol, o.Transport.DestinationPort),
			sm, dm, null(o.Ethernet.EtherType), o.CapturedLength, null(o.DNS.MessageType), null(o.DNS.QueryName), null(o.DNS.QueryType),
			o.TLS.ClientHelloObserved, null(o.TLS.SNI), null(o.ARP.Operation), c.KernelOffloadSuspected, e.rawCell(raw))
		if err := e.add("sensor_observation", row...); err != nil {
			return err
		}
		for i, q := range o.DNS.Questions {
			if err := e.add("sensor_dns_question", at, id, i, q.Name, q.Type); err != nil {
				return err
			}
		}
		for _, section := range []struct {
			name string
			rows []json.RawMessage
		}{{"answer", o.DNS.Answers}, {"authority", o.DNS.Authorities}, {"additional", o.DNS.Additionals}} {
			for i, v := range section.rows {
				var dr struct {
					Name  string `json:"name"`
					Type  string `json:"type"`
					Class string `json:"class"`
					TTL   int64  `json:"ttl"`
					Value string `json:"value"`
				}
				if err := json.Unmarshal(v, &dr); err != nil {
					return err
				}
				if err := e.add("sensor_dns_record", at, id, section.name, i, dr.Name, dr.Type, null(dr.Class), dr.TTL, null(dr.Value), json.RawMessage(v)); err != nil {
					return err
				}
			}
		}
	case "conntrack":
		var r struct {
			projectionHeader
			ID              uint32 `json:"id"`
			EventType       string `json:"event_type"`
			SourceNAT       bool   `json:"source_nat"`
			DestinationNAT  bool   `json:"destination_nat"`
			TCPState        string `json:"tcp_state"`
			Assured         bool   `json:"assured"`
			Confirmed       bool   `json:"confirmed"`
			SeenReply       bool   `json:"seen_reply"`
			Dying           bool   `json:"dying"`
			Offload         bool   `json:"offload"`
			HardwareOffload bool   `json:"hardware_offload"`
            Unreplied bool `json:"unreplied"`
			TimeoutSeconds  uint64 `json:"timeout_seconds"`
			Status          uint64 `json:"status"`
			Mark            uint64 `json:"mark"`
			Original        struct {
				Family          string `json:"family"`
				Protocol        string `json:"protocol"`
				SourceIP        string `json:"source_ip"`
				DestinationIP   string `json:"destination_ip"`
				SourcePort      int    `json:"source_port"`
				DestinationPort int    `json:"destination_port"`
                ProtocolNumber uint8 `json:"protocol_number"`
                ICMPID uint16 `json:"icmp_id"`
                ICMPType uint8 `json:"icmp_type"`
                ICMPCode uint8 `json:"icmp_code"`
			} `json:"original"`
			Reply struct {
				Family          string `json:"family"`
				Protocol        string `json:"protocol"`
				SourceIP        string `json:"source_ip"`
				DestinationIP   string `json:"destination_ip"`
				SourcePort      int    `json:"source_port"`
				DestinationPort int    `json:"destination_port"`
                ProtocolNumber uint8 `json:"protocol_number"`
                ICMPID uint16 `json:"icmp_id"`
                ICMPType uint8 `json:"icmp_type"`
                ICMPCode uint8 `json:"icmp_code"`
			} `json:"reply"`
			OriginalCounters struct {
				Present bool   `json:"present"`
				Packets uint64 `json:"packets"`
				Bytes   uint64 `json:"bytes"`
			} `json:"original_counters"`
			ReplyCounters struct {
				Present bool   `json:"present"`
				Packets uint64 `json:"packets"`
				Bytes   uint64 `json:"bytes"`
			} `json:"reply_counters"`
		}
		if err := json.Unmarshal(raw, &r); err != nil {
			return err
		}
		if validate {if err:=validateNativeEnvelope(stream,raw,expectedSensor,r.projectionHeader,"",r.EventType);err!=nil{return err}}
		_, _, _, _, _, common, err := commonFields(r.projectionHeader)
		if err != nil { return err }
		oi, err := e.projectIP(r.Original.SourceIP)
		if err != nil {
			return err
		}
		od, err := e.projectIP(r.Original.DestinationIP)
		if err != nil {
			return err
		}
		ri, err := e.projectIP(r.Reply.SourceIP)
		if err != nil {
			return err
		}
		rd, err := e.projectIP(r.Reply.DestinationIP)
		if err != nil {
			return err
		}
		oc := r.OriginalCounters
		rc := r.ReplyCounters
		var op,ob,rp,rb any
		if oc.Present {
			op = oc.Packets
			ob = oc.Bytes
		}
		if rc.Present {
			rp = rc.Packets
			rb = rc.Bytes
		}
		row := append(common,
			uint64(r.ID), r.EventType,
			null(r.Original.Family), null(r.Original.Protocol), oi, od, projectPort(r.Original.Protocol, r.Original.SourcePort), projectPort(r.Original.Protocol, r.Original.DestinationPort),
			null(r.Reply.Family), null(r.Reply.Protocol), ri, rd, projectPort(r.Reply.Protocol, r.Reply.SourcePort), projectPort(r.Reply.Protocol, r.Reply.DestinationPort),
			r.SourceNAT, r.DestinationNAT, null(r.TCPState), r.Assured, r.Confirmed, r.SeenReply, r.Dying, r.Offload, r.HardwareOffload,
			r.TimeoutSeconds, r.Status, r.Mark, oc.Present, op, ob, rc.Present, rp, rb, e.rawCell(raw))
		if e.relational {
            // Preserve zero ports and counter values even when the presence
            // flags are false. Presence and value are distinct wire facts.
            row[7]=r.TimestampSource
            row[10],row[11]=r.Original.Family,r.Original.Protocol
            row[14],row[15]=r.Original.SourcePort,r.Original.DestinationPort
            row[16],row[17]=r.Reply.Family,r.Reply.Protocol
            row[20],row[21]=r.Reply.SourcePort,r.Reply.DestinationPort
            row[24]=r.TCPState
            row[35],row[36],row[38],row[39]=oc.Packets,oc.Bytes,rc.Packets,rc.Bytes
            row=append(row,r.Unreplied,int(r.Original.ProtocolNumber),int(r.Original.ICMPID),int(r.Original.ICMPType),int(r.Original.ICMPCode),
                int(r.Reply.ProtocolNumber),int(r.Reply.ICMPID),int(r.Reply.ICMPType),int(r.Reply.ICMPCode),
                relationalTextState(r.Original.SourceIP,r.Original.DestinationIP,r.Reply.SourceIP,r.Reply.DestinationIP))
        }
        if err := e.add("sensor_conntrack_event", row...); err != nil {
			return err
		}
	case "identity":
		var r struct {
			projectionHeader
			ExpectedIntervalSeconds int64  `json:"expected_interval_seconds"`
			Source                  string `json:"source"`
			SourcePath              string `json:"source_path"`
			Endpoints               []struct {
				IP             string `json:"ip"`
				MAC            string `json:"mac"`
				Hostname       string `json:"hostname"`
				FQDN           string `json:"fqdn"`
				LeaseExpiresAt string `json:"lease_expires_at"`
			} `json:"endpoints"`
		}
		if err := json.Unmarshal(raw, &r); err != nil {
			return err
		}
		if validate {if err:=validateNativeEnvelope(stream,raw,expectedSensor,r.projectionHeader,"","");err!=nil{return err}}
		observed, at, id, order, segOrd, _, err := commonFields(r.projectionHeader)
		if err != nil { return err }
		if r.ExpectedIntervalSeconds <= 0 {
			return fmt.Errorf("identity expected_interval_seconds missing/invalid")
		}
		snapshot := id
		row:=[]any{snapshot,ctx.SensorUUID,ctx.BatchUUID,order,segOrd,at,observed.UnixNano(),r.ExpectedIntervalSeconds,requiredText(r.Source),requiredText(r.SourcePath),e.rawCell(raw)}
        if e.relational {row[8],row[9]=r.Source,r.SourcePath;row=append(row,r.Endpoints==nil)}
        if err := e.add("sensor_identity_snapshot", row...); err != nil {
			return err
		}
		for i, ep := range r.Endpoints {
			ip, err := e.projectIP(ep.IP)
			if err != nil {
				return err
			}
			mac, err := e.projectMAC(ep.MAC)
			if err != nil {
				return err
			}
			expires, err := projectOptionalTime(ep.LeaseExpiresAt)
			if err != nil {
				return err
			}
			var original json.RawMessage
            if !e.relational {original,err=json.Marshal(ep);if err!=nil{return err}}
            row:=[]any{snapshot,i,ip,mac,null(ep.Hostname),null(ep.FQDN),expires,original}
            if e.relational {
                row[4],row[5]=ep.Hostname,ep.FQDN
                var ns any
                if t,ok:=expires.(time.Time);ok {row[6]=t.Truncate(time.Second);ns=t.Nanosecond()}
                row=append(row,int(relationalTextState(ep.IP,ep.MAC,ep.LeaseExpiresAt)),ns)
            }
            if err := e.add("sensor_identity_endpoint",row...); err != nil {
				return err
			}
		}
	case "health":
        if e.relational{return e.appendRelationalHealth(ctx,segmentOrdinal,raw,expectedSensor)}
		var r struct {
			projectionHeader
			ExpectedIntervalSeconds int64 `json:"expected_interval_seconds"`
			Final                   bool  `json:"final"`
			Capture                 struct {
				StartedAt             string `json:"started_at"`
				ObservationsWritten   uint64 `json:"observations_written"`
				ObservationsDiscarded uint64 `json:"observations_discarded"`
				WriteFailures         uint64 `json:"write_failures"`
			} `json:"capture"`
			Conntrack struct {
				Enabled         bool   `json:"enabled"`
				EventsReceived  uint64 `json:"events_received"`
				ReceiveOverruns uint64 `json:"receive_overruns"`
			} `json:"conntrack"`
		}
		if err := json.Unmarshal(raw, &r); err != nil {
			return err
		}
		if validate {if err:=validateNativeEnvelope(stream,raw,expectedSensor,r.projectionHeader,"","");err!=nil{return err}}
		observed, at, id, order, segOrd, _, err := commonFields(r.projectionHeader)
		if err != nil { return err }
		if r.ExpectedIntervalSeconds <= 0 {
			return fmt.Errorf("health expected_interval_seconds missing/invalid")
		}
		capture, err := projectOptionalTime(r.Capture.StartedAt)
		if err != nil {
			return err
		}
		if capture == nil {
			return fmt.Errorf("health missing capture.started_at")
		}
		if err := e.add("sensor_health", id, ctx.SensorUUID, ctx.BatchUUID, order, segOrd, at, observed.UnixNano(), capture, r.ExpectedIntervalSeconds, r.Final, r.Capture.ObservationsWritten, r.Capture.ObservationsDiscarded, r.Capture.WriteFailures, r.Conntrack.Enabled, r.Conntrack.EventsReceived, r.Conntrack.ReceiveOverruns, e.rawCell(raw)); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown stream %q", stream)
	}
	e.Count++
	return nil
}
