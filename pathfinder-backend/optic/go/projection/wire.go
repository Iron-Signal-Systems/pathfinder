// Package projection defines the authenticated observation handoff. It has
// no SoR database access, socket listener, disk spool or network transport.
// A producer must read only committed accepted observations; a signature
// authenticates that producer, not independent proof of SoR acceptance.
package projection

import (
 "bytes"
 "crypto/ed25519"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "net/netip"
 "regexp"
 "strconv"
 "strings"
 "unicode/utf8"
)

const Version=1
const Profile="pathfinder-accepted-observation-ip-v1"
const MaxRecords=4096
const MaxBytes=8<<20
var identifier=regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$")
var uuid=regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")
var hex256=regexp.MustCompile("^[0-9a-f]{64}$")
var zeroDigest=strings.Repeat("0",64)

// Observation mirrors a narrow subset of SoR sensor_observation. Missing
// values are null, not inferred. DNS and SNI preserve exact observed spelling;
// later match normalization must explicitly decline unsupported names.
type Observation struct{
 ID string
 Ordinal int64
 ObservedNS int64
 Interface string
 VLAN *int32
 Protocol *string
 SourceIP,DestinationIP *string
 SourcePort,DestinationPort *uint16
 DNSQuery,TLSName *string
}

// A window covers consecutive original observation ordinals, including rows
// without network evidence. Windows never cross original batch boundaries.
// Sequence and previous digest order the producer's durable projection log;
// observed time is not a cursor. Epoch changes require owner authorization.
type Window struct{
 Version int
 Profile,Authority,Scope,Epoch string
 Sequence int64
 PreviousSHA256 string
 SensorID,BatchID string
 PayloadSHA256 string
 BatchRecords,FirstOrdinal int64
 Records []Observation
}
type envelope struct{ Message json.RawMessage; Signature []byte }
type Binding struct{Authority,Scope,Epoch string; PublicKey ed25519.PublicKey}
type Cursor struct{Sequence int64; SHA256 string}
type Verified struct{Window Window; SHA256 string}

func observationID(batch string,ordinal int64)string{
 // Exactly sensorsor.sourceRecordID: NUL-delimited preimage, SHA256,
 // historical UUID version/variant bits.
 d:=sha256.Sum256([]byte("sensor-source-record-v1\x00"+batch+"\x00"+strconv.FormatInt(ordinal,10)))
 d[6]=(d[6]&15)|64;d[8]=(d[8]&63)|128
 s:=hex.EncodeToString(d[:16])
 return s[:8]+"-"+s[8:12]+"-"+s[12:16]+"-"+s[16:20]+"-"+s[20:]
}
func ObservationID(batch string,ordinal int64)(string,error){
 if !uuid.MatchString(batch)||ordinal<1{return "",errors.New("invalid original identity")}
 return observationID(batch,ordinal),nil
}
func textValid(s string,max int)bool{
 return len(s)>0&&len(s)<=max&&utf8.ValidString(s)&&!strings.ContainsRune(s,0)
}
func optionalText(s *string,max int)bool{
 return s==nil||(textValid(*s,max)&&*s!="not_known"&&*s!="no_record")
}
func addressValid(s *string)bool{
 if s==nil{return true}
 a,e:=netip.ParseAddr(*s)
 return e==nil&&a.Zone()==""&&!a.Is4In6()&&a.String()==*s
}
func validate(w Window)error{
 if w.Version!=Version||w.Profile!=Profile||!identifier.MatchString(w.Authority)||!identifier.MatchString(w.Scope)||!uuid.MatchString(w.Epoch)||!uuid.MatchString(w.SensorID)||!uuid.MatchString(w.BatchID)||!hex256.MatchString(w.PayloadSHA256)||w.PayloadSHA256==zeroDigest||!hex256.MatchString(w.PreviousSHA256)||w.Sequence<1||(w.Sequence==1)!=(w.PreviousSHA256==zeroDigest)||w.BatchRecords<1||w.FirstOrdinal<1||w.FirstOrdinal>w.BatchRecords||len(w.Records)<1||len(w.Records)>MaxRecords||int64(len(w.Records))-1>w.BatchRecords-w.FirstOrdinal{
  return errors.New("invalid projection window identity or bounds")
 }
 for i,o:=range w.Records{
  ordinal:=w.FirstOrdinal+int64(i)
  if o.Ordinal!=ordinal||o.ID!=observationID(w.BatchID,ordinal)||o.ObservedNS<=0||!textValid(o.Interface,256)||!optionalText(o.Protocol,64)||!optionalText(o.DNSQuery,1024)||!optionalText(o.TLSName,1024)||!addressValid(o.SourceIP)||!addressValid(o.DestinationIP)||o.VLAN!=nil&&(*o.VLAN<0||*o.VLAN>4095){
   return fmt.Errorf("invalid projected observation ordinal %d",ordinal)
  }
 }
 return nil
}
func digest(data []byte)string{d:=sha256.Sum256(data);return hex.EncodeToString(d[:])}

// Sign is used by a trusted exporter, never by the OPTIC runtime. The
// exporter must separately prove the batch was accepted before signing.
func Sign(w Window,key ed25519.PrivateKey)([]byte,error){
 if len(key)!=ed25519.PrivateKeySize{return nil,errors.New("invalid projection private key")}
 if err:=validate(w);err!=nil{return nil,err}
 raw,err:=json.Marshal(w);if err!=nil{return nil,err}
 out,err:=json.Marshal(envelope{raw,ed25519.Sign(key,raw)})
 if err!=nil{return nil,err};if len(out)>MaxBytes{return nil,errors.New("projection byte limit")}
 return out,nil
}

// Verify checks canonical bytes and an independently pinned authority, scope,
// epoch and public key. No untrusted key or freshness inference is accepted;
// historical observation event times are intentionally allowed.
func Verify(data []byte,b Binding)(Verified,error){
 var z Verified;var e envelope;var w Window
 if len(data)==0||len(data)>MaxBytes||len(b.PublicKey)!=ed25519.PublicKeySize||!identifier.MatchString(b.Authority)||!identifier.MatchString(b.Scope)||!uuid.MatchString(b.Epoch){return z,errors.New("invalid projection verification input")}
 if err:=json.Unmarshal(data,&e);err!=nil{return z,err}
 canonical,err:=json.Marshal(e)
 if err!=nil||!bytes.Equal(canonical,data)||!ed25519.Verify(b.PublicKey,e.Message,e.Signature){return z,errors.New("invalid projection signature or envelope")}
 if err=json.Unmarshal(e.Message,&w);err!=nil{return z,err}
 canonical,err=json.Marshal(w)
 if err!=nil||!bytes.Equal(canonical,e.Message){return z,errors.New("noncanonical projection message")}
 if err=validate(w);err!=nil{return z,err}
 if w.Authority!=b.Authority||w.Scope!=b.Scope||w.Epoch!=b.Epoch{return z,errors.New("projection binding mismatch")}
 return Verified{w,digest(e.Message)},nil
}

// Next checks against a durable committed cursor. Only the identical current
// receipt is a replay here; older replays require lookup of their exact receipt.
// A missing sequence is a coverage gap, never a reason to advance a cursor.
// Caller must commit data and cursor atomically; this method stores nothing.
func(v Verified)Next(c Cursor)(Cursor,bool,error){
 if err:=validate(v.Window);err!=nil{return c,false,err}
 raw,err:=json.Marshal(v.Window)
 if err!=nil||!hex256.MatchString(v.SHA256)||digest(raw)!=v.SHA256{return c,false,errors.New("projection digest mismatch")}
 if c.Sequence<0||!hex256.MatchString(c.SHA256)||(c.Sequence==0)!=(c.SHA256==zeroDigest){return c,false,errors.New("invalid committed cursor")}
 if v.Window.Sequence==c.Sequence&&v.SHA256==c.SHA256{return c,true,nil}
 if c.Sequence==int64(1<<63-1)||v.Window.Sequence!=c.Sequence+1||v.Window.PreviousSHA256!=c.SHA256{return c,false,errors.New("projection gap, stale replay or conflicting sequence")}
 return Cursor{v.Window.Sequence,v.SHA256},false,nil
}
func InitialCursor()Cursor{return Cursor{0,zeroDigest}}
