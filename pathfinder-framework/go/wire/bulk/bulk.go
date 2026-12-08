// Package bulk defines a bounded streaming transfer envelope for existing
// immutable compressed Pathfinder batches. This is a wire contract only:
// neither decoding nor digest validation grants permission to reclaim custody.
package bulk

import (
 "bytes"
 "compress/gzip"
 "crypto/sha256"
 "encoding/binary"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "regexp"
)

const (
 Path = "/v1/sensor/bulk"
 MediaType = "application/vnd.pathfinder.bulk-v1"
 MaxWireBytes int64 = 4 << 30
 MaxManifestBytes = 4 << 20
 MaxMembers = 4096
 MaxMemberBytes = 1 << 30
 MaxMemberRecords = 1000000
 // Full-buffer compatibility APIs are not the managed streaming path.
 MaxBufferedMemberBytes = 8 << 20
 MaxBufferedMemberRecords = 25000
 MaxRawBytes int64 = 8 << 30
 MaxRecords int64 = 10000000
)
var identity=regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$")
var magic=[8]byte{'P','F','B','U','L','K',1,0}

// Descriptor deliberately matches the existing durable sender descriptor.
// Original sensor, stream, schema, batch ID, counts and hashes do not change.
type Descriptor struct {
 SensorID string `json:"sensor_id"`
 Stream string `json:"stream"`
 SchemaVersion string `json:"schema_version"`
 BatchID string `json:"batch_id"`
 PayloadSHA256 string `json:"payload_sha256"`
 PayloadBytes int `json:"payload_bytes"`
 RecordCount int `json:"record_count"`
 Encoding string `json:"encoding"`
 EncodedSHA256 string `json:"encoded_sha256"`
 EncodedBytes int `json:"encoded_bytes"`
}
type Manifest struct{
 Members []Descriptor `json:"members"`
}
type Plan struct{
 Manifest Manifest
 ID string // SHA256 of exact canonical manifest bytes
 WireBytes, RawBytes, Records int64
}
func digest(s string)bool{
 b,e:=hex.DecodeString(s);return e==nil&&len(b)==32&&hex.EncodeToString(b)==s
}
// IsWirelessStream identifies the reserved wireless framing roster only.
// Recognition is not permission to deliver or admit an original.
func IsWirelessStream(s string)bool{
 switch s{case "wifi","bluetooth_classic","bluetooth_le":return true;default:return false}
}
func(d Descriptor) validate()error{
 valid:=false
 switch d.Stream{
 // Framing support is not receiver admission; the receiver must validate every record.
 case "observations":valid=d.SchemaVersion=="5"||d.SchemaVersion=="6"||d.SchemaVersion=="7"
 case "conntrack","identity","wifi","bluetooth_classic","bluetooth_le":valid=d.SchemaVersion=="1"
 case "health":valid=d.SchemaVersion=="2"
 }
 if !valid||!identity.MatchString(d.SensorID)||!identity.MatchString(d.BatchID)||
 !digest(d.PayloadSHA256)||!digest(d.EncodedSHA256)||d.PayloadBytes<1||d.PayloadBytes>MaxMemberBytes||
 d.EncodedBytes<1||d.EncodedBytes>MaxMemberBytes||d.RecordCount<1||d.RecordCount>MaxMemberRecords||
 (d.Encoding!="gzip"&&d.Encoding!="identity"){return errors.New("bulk: invalid member descriptor")}
 if d.Encoding=="identity"&&(d.PayloadBytes!=d.EncodedBytes||d.PayloadSHA256!=d.EncodedSHA256){return errors.New("bulk: inconsistent identity encoding")}
 return nil
}
// BuildPlan validates a manifest without opening, copying or decompressing
// payloads. Wire limit includes framing and manifest, not only gzip bytes.
func BuildPlan(m Manifest,limit int64)(Plan,error){
 var p Plan
 if limit<1||limit>MaxWireBytes||len(m.Members)<1||len(m.Members)>MaxMembers{return p,errors.New("bulk: manifest/member limit")}
 seen:=map[string]bool{}
 sensor:=m.Members[0].SensorID
 raw,err:=json.Marshal(m);if err!=nil{return p,err}
 if len(raw)>MaxManifestBytes{return p,errors.New("bulk: manifest bytes limit")}
 p.WireBytes=12+int64(len(raw))
 for _,d:=range m.Members{
  if err=d.validate();err!=nil{return Plan{},err}
  key:=d.Stream+"\x00"+d.BatchID
  if d.SensorID!=sensor||seen[key]{return Plan{},errors.New("bulk: mixed sensor or repeated identity")}
  seen[key]=true
  p.WireBytes+=int64(d.EncodedBytes)
  p.RawBytes+=int64(d.PayloadBytes)
  p.Records+=int64(d.RecordCount)
  if p.WireBytes>limit||p.RawBytes>MaxRawBytes||p.Records>MaxRecords{return Plan{},errors.New("bulk: aggregate limit")}
 }
 h:=sha256.Sum256(raw)
 p.ID=hex.EncodeToString(h[:])
 p.Manifest=Manifest{Members:append([]Descriptor(nil),m.Members...)}
 return p,nil
}
// Write streams the original encoded members in manifest order. The source
// must return an independently owned reader per member. No whole-container
// allocation or recompression. A write error cannot authorize settlement.
func Write(w io.Writer,m Manifest,limit int64,open func(Descriptor)(io.ReadCloser,error))(Plan,error){
 p,err:=BuildPlan(m,limit);if err!=nil{return Plan{},err}
 if w==nil||open==nil{return Plan{},errors.New("bulk: missing writer/source")}
 if err=writePlanHeader(w,p);err!=nil{return Plan{},err}
 for _,d:=range p.Manifest.Members{
  r,e:=open(d);if e!=nil{return Plan{},e}
  h:=sha256.New()
  n,e:=io.CopyN(io.MultiWriter(w,h),r,int64(d.EncodedBytes))
  if e==nil&&n==int64(d.EncodedBytes){
   var b [1]byte
   if n,e2:=io.ReadFull(r,b[:]);n!=0||e2!=io.EOF{e=errors.New("bulk: source member trailing bytes")}
  }
  ce:=r.Close()
  if e!=nil{return Plan{},e};if ce!=nil{return Plan{},ce}
  if hex.EncodeToString(h.Sum(nil))!=d.EncodedSHA256{return Plan{},errors.New("bulk: source encoded digest mismatch")}
 }
 return p,nil
}
// ReadManifest consumes only bounded canonical metadata. Caller must verify
// authenticated sensor identity before processing any member.
func ReadManifest(r io.Reader,limit int64)(Plan,error){
 if r==nil||limit<1||limit>MaxWireBytes{return Plan{},errors.New("bulk: invalid reader/limit")}
 var prefix [12]byte
 if _,err:=io.ReadFull(r,prefix[:]);err!=nil{return Plan{},err}
 if !bytes.Equal(prefix[:8],magic[:]){return Plan{},errors.New("bulk: invalid magic/version")}
 n:=int(binary.BigEndian.Uint32(prefix[8:]))
 if n<1||n>MaxManifestBytes||12+int64(n)>limit{return Plan{},errors.New("bulk: manifest length")}
 raw:=make([]byte,n)
 if _,err:=io.ReadFull(r,raw);err!=nil{return Plan{},err}
 var m Manifest
 if err:=json.Unmarshal(raw,&m);err!=nil{return Plan{},err}
 p,err:=BuildPlan(m,limit);if err!=nil{return Plan{},err}
 canonical,err:=json.Marshal(p.Manifest);if err!=nil||!bytes.Equal(raw,canonical){return Plan{},errors.New("bulk: noncanonical manifest")}
 return p,nil
}
// ReadMembers keeps at most one encoded member in memory, verifies its exact
// hash, and rejects trailing bytes. A handler must NOT publish an aggregate
// receipt until this succeeds and all members are durably preserved.
// ReadMembers verifies every encoded member before invoking the visitor.
func ReadMembers(r io.Reader,p Plan,visit func(Descriptor,[]byte)error)error{
 if visit==nil{return errors.New("bulk: missing visitor")}
 return ReadMemberFrames(r,p,func(d Descriptor,payload []byte)error{
  h:=sha256.Sum256(payload)
  if hex.EncodeToString(h[:])!=d.EncodedSHA256{return fmt.Errorf("bulk: encoded digest mismatch for member %s",d.BatchID)}
  return visit(d,payload)
 })
}

// ReadMemberFrames verifies framing and bounds, NOT member hashes.
// The visitor owns each frame and MUST validate the encoded and original
// evidence before publication. This permits a bounded receiver worker
// to do the encoded hash once rather than on the serial reader as well.
func ReadMemberFrames(r io.Reader,p Plan,visit func(Descriptor,[]byte)error)error{
 if r==nil||visit==nil{return errors.New("bulk: missing reader/visitor")}
 check,err:=BuildPlan(p.Manifest,MaxWireBytes)
 if err!=nil||check.ID!=p.ID||check.WireBytes!=p.WireBytes||check.RawBytes!=p.RawBytes||check.Records!=p.Records{return errors.New("bulk: invalid plan")}
 for _,d:=range check.Manifest.Members{
  if d.EncodedBytes>MaxBufferedMemberBytes||d.PayloadBytes>MaxBufferedMemberBytes||d.RecordCount>MaxBufferedMemberRecords{return errors.New("bulk: large member requires streaming API")}
  payload:=make([]byte,d.EncodedBytes)
  if _,err=io.ReadFull(r,payload);err!=nil{return err}
  if err=visit(d,payload);err!=nil{return err}
 }
 var b [1]byte
 if n,e:=io.ReadFull(r,b[:]);n!=0||e!=io.EOF{return errors.New("bulk: trailing data")}
 return nil
}

// DecodeMember verifies the bounded original payload, including gzip
// checksum and exact decoded length. Never trust manifest sizes alone.
func DecodeMember(d Descriptor,encoded []byte)([]byte,error){
 raw,err:=DecodeMemberPayload(d,encoded)
 if err!=nil{return nil,err}
 h:=sha256.Sum256(raw)
 if hex.EncodeToString(h[:])!=d.PayloadSHA256||bytes.Count(raw,[]byte{'\n'})!=d.RecordCount{return nil,errors.New("bulk: raw digest/count mismatch")}
 return raw,nil
}

// DecodeMemberPayload validates the descriptor, encoded SHA256, gzip
// stream and exact decoded length/termination. The result is NOT fully
// verified evidence: the receiver MUST independently validate the raw
// SHA256 and record count before publication. DecodeMember is the
// complete validation API for other callers.
func DecodeMemberPayload(d Descriptor,encoded []byte)([]byte,error){
 if err:=d.validate();err!=nil{return nil,err}
 if d.EncodedBytes>MaxBufferedMemberBytes||d.PayloadBytes>MaxBufferedMemberBytes||d.RecordCount>MaxBufferedMemberRecords{return nil,errors.New("bulk: large member requires streaming API")}
 if len(encoded)!=d.EncodedBytes{return nil,errors.New("bulk: encoded length mismatch")}
 h:=sha256.Sum256(encoded)
 if hex.EncodeToString(h[:])!=d.EncodedSHA256{return nil,errors.New("bulk: encoded digest mismatch")}
 var raw []byte
 if d.Encoding=="identity"{raw=encoded}else{
  gz,err:=gzip.NewReader(bytes.NewReader(encoded));if err!=nil{return nil,err}
  raw,err=io.ReadAll(io.LimitReader(gz,int64(d.PayloadBytes)+1))
  ce:=gz.Close();if err!=nil{return nil,err};if ce!=nil{return nil,ce}
 }
 if len(raw)!=d.PayloadBytes||len(raw)==0||raw[len(raw)-1]!='\n'{return nil,errors.New("bulk: raw length or termination mismatch")}
 return raw,nil
}

type Receipt struct{
 SensorID string `json:"sensor_id"`
 Stream string `json:"stream"`
 BatchID string `json:"batch_id"`
 SHA256 string `json:"sha256"`
 RecordCount int `json:"record_count"`
 AlreadyPreserved bool `json:"already_preserved"`
}
type Response struct{
 Status string `json:"status"`
 ManifestSHA256 string `json:"manifest_sha256"`
 Indexed bool `json:"indexed"`
 Receipts []Receipt `json:"receipts"`
}
const MaxResponseBytes=4<<20
// ValidateResponse requires exact ordered membership, no missing, extra,
// substituted or duplicate receipt. Transport success alone never settles.
func ValidateResponse(p Plan,r Response)error{
 if r.Status!="preserved"||r.Indexed||r.ManifestSHA256!=p.ID||len(r.Receipts)!=len(p.Manifest.Members){return errors.New("bulk: mismatched receipt roster")}
 for i,d:=range p.Manifest.Members{
  v:=r.Receipts[i]
  if v.SensorID!=d.SensorID||v.Stream!=d.Stream||v.BatchID!=d.BatchID||v.SHA256!=d.PayloadSHA256||v.RecordCount!=d.RecordCount{return errors.New("bulk: mismatched member receipt")}
 }
 return nil
}

// WriteHeader writes exactly the canonical manifest-first wire prefix.
// Local payload-first storage may expose these same bytes without rewriting
// any compressed member. No new wire version is introduced.
func WriteHeader(w io.Writer,m Manifest,limit int64)(Plan,error){
 p,err:=BuildPlan(m,limit);if err!=nil{return Plan{},err}
 if w==nil{return Plan{},errors.New("bulk: missing writer")}
 if err=writePlanHeader(w,p);err!=nil{return Plan{},err}
 return p,nil
}
func writePlanHeader(w io.Writer,p Plan)error{
 raw,err:=json.Marshal(p.Manifest);if err!=nil{return err}
 var prefix [12]byte
 copy(prefix[:8],magic[:]);binary.BigEndian.PutUint32(prefix[8:],uint32(len(raw)))
 if _,err=io.Copy(w,bytes.NewReader(prefix[:]));err!=nil{return err}
 if _,err=io.Copy(w,bytes.NewReader(raw));err!=nil{return err}
 return nil
}
