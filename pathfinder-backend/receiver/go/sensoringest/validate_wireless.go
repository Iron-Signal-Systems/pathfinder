package sensoringest

import (
 "bytes"
 "context"
 "fmt"
 "io"
 "math"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
)

// WirelessSummary is derived from a fully verified candidate original.
// Records counts source lines, Reports counts the reports represented by
// their summaries. Bounds are actual observed extrema, not window starts.
// This is NOT a durable READY receipt or permission to reclaim custody.
type WirelessSummary struct {
 Records int64
 Reports int64
 FirstNS,LastNS int64
}
func(s WirelessSummary) FirstObservedAt()time.Time{return time.Unix(0,s.FirstNS).UTC()}
func(s WirelessSummary) LastObservedAt()time.Time{return time.Unix(0,s.LastNS).UTC()}

type wirelessLineProof struct{
 ctx context.Context
 stream,sensor string
 tail []byte
 summary WirelessSummary
}
func(wp *wirelessLineProof) line(raw []byte)error{
 if e:=wp.ctx.Err();e!=nil{return e}
 if len(raw)==0||len(raw)>w.MaxRecordBytes||wp.summary.Records>=bulk.MaxMemberRecords{return ErrInvalidBatch}
 var first,last,count int64
 switch wp.stream{
 case "wifi":
  r,e:=w.Decode[w.WiFiFacts](raw,wp.sensor);if e!=nil{return fmt.Errorf("%w: wifi: %v",ErrMalformed,e)}
  first,last,count=r.FirstNS,r.LastNS,r.Count
 case "bluetooth_classic":
  r,e:=w.Decode[w.ClassicFacts](raw,wp.sensor);if e!=nil{return fmt.Errorf("%w: classic: %v",ErrMalformed,e)}
  first,last,count=r.FirstNS,r.LastNS,r.Count
 case "bluetooth_le":
  r,e:=w.Decode[w.LEFacts](raw,wp.sensor);if e!=nil{return fmt.Errorf("%w: LE: %v",ErrMalformed,e)}
  first,last,count=r.FirstNS,r.LastNS,r.Count
 default:return ErrUnsupported
 }
 s:=&wp.summary
 if count>math.MaxInt64-s.Reports{return fmt.Errorf("%w: represented report overflow",ErrInvalidBatch)}
 if s.Records==0||first<s.FirstNS{s.FirstNS=first}
 if s.Records==0||last>s.LastNS{s.LastNS=last}
 s.Records++;s.Reports+=count
 return nil
}
func(wp *wirelessLineProof) Write(p []byte)(int,error){
 if e:=wp.ctx.Err();e!=nil{return 0,e}
 rest:=p
 for len(rest)>0{
  line,next,found:=bytes.Cut(rest,[]byte{'\n'})
  if len(line)>w.MaxRecordBytes-len(wp.tail){return 0,ErrInvalidBatch}
  if !found{wp.tail=append(wp.tail,line...);break}
  if len(wp.tail)>0{
   wp.tail=append(wp.tail,line...)
   if e:=wp.line(wp.tail);e!=nil{return 0,e}
   wp.tail=wp.tail[:0]
  }else if e:=wp.line(line);e!=nil{return 0,e}
  rest=next
 }
 return len(p),nil
}

// ValidateWirelessCandidateMember reuses the shared bulk streaming proof:
// encoded and raw lengths/digests, gzip integrity, line count and final
// LF, plus strict per-stream wireless decoding and exact timestamp bounds.
// It consumes one independently bounded member reader. It never opens,
// writes or publishes custody and is intentionally not live dispatch.
func ValidateWirelessCandidateMember(ctx context.Context,d bulk.Descriptor,encoded io.Reader,expectedSensor string)(WirelessSummary,error){
 var zero WirelessSummary
 if ctx==nil||encoded==nil||expectedSensor==""{return zero,ErrInvalidBatch}
 if d.SensorID!=expectedSensor{return zero,ErrSensorMismatch}
 if !bulk.IsWirelessStream(d.Stream)||d.SchemaVersion!="1"{return zero,ErrUnsupported}
 wp:=wirelessLineProof{ctx:ctx,stream:d.Stream,sensor:expectedSensor}
 if e:=bulk.DecodeMemberTo(d,encoded,&wp);e!=nil{return zero,e}
 if e:=ctx.Err();e!=nil{return zero,e}
 if len(wp.tail)!=0||wp.summary.Records!=int64(d.RecordCount){return zero,ErrInvalidBatch}
 return wp.summary,nil
}
