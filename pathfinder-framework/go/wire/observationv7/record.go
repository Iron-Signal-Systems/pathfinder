// Package observationv7 defines the explicitly admitted expanded observation wire record.
// Managed V7 transport and SoR admission require their respective authorization gates.
package observationv7
import(
 "errors"
 "time"
 protocol "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationprotocol"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
)
const Version="7"
type Record struct{
 v6.Record
 Control *protocol.ControlEvidence `json:"control,omitempty"`
}
// AppendCanonical uses the existing direct base encoder, then appends
// only present typed extensions in the same output buffer.
func AppendCanonical(dst []byte,r Record)([]byte,error){
 if r.SchemaVersion!=Version{return dst,errors.New("invalid candidate observation version")}
 out,err:=v6.AppendCanonical(dst,r.Record);if err!=nil{return dst,err}
 if r.Control!=nil{
  out=out[:len(out)-1];out=append(out,",\"control\":"...)
  out=protocol.AppendControlCanonical(out,*r.Control);out=append(out,'}')
 }
 if len(out)-len(dst)>v6.MaxArchiveRecordBytes{return dst,errors.New("candidate observation exceeds wire limit")}
 return out,nil
}
// AppendNative consumes an exclusively owned base capture record and
// already decoded extension. The base is packed once; V6 admission is
// unaffected. Callers must not retry with the mutated base on error.
func AppendNative(dst []byte,base *v6.Record,ext protocol.FrameProtocols,at time.Time)([]byte,error){
 return AppendNativeControl(dst,base,protocol.ControlFromFrame(ext),at)
}

// AppendNativeControl lets a capture queue own only the sparse extension,
// rather than carrying the full dispatch structure on every packet.
func AppendNativeControl(dst []byte,base *v6.Record,control *protocol.ControlEvidence,at time.Time)([]byte,error){
 if err:=v6.PrepareNative(base,at);err!=nil{return dst,err}
 r:=Record{Record:*base,Control:control};r.SchemaVersion=Version
 return AppendCanonical(dst,r)
}
