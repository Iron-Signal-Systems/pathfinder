package observationv6

import(
 "bufio"
 "bytes"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"

 v5 "github.com/Iron-Signal-Systems/pathfinder/sensors/unifi/udm-pro/internal/observation"
)

const MaxArchiveRecordBytes=4<<20

type ConversionStats struct{
 Records uint64 `json:"records"`
 SourceBytes uint64 `json:"source_bytes"`
 V6Bytes uint64 `json:"v6_bytes"`
 SourceSHA256 string `json:"source_sha256"`
 V6SHA256 string `json:"v6_sha256"`
 Kinds map[string]uint64 `json:"kinds"`
}

// ConvertArchive converts only canonical typed sensor V5 observations.
// Input and output are streaming NDJSON; source is never modified. Refuse
// unknown, missing, duplicate or reordered fields instead of silently
// normalizing arbitrary JSON into apparently complete typed evidence.
// Whitespace outside string values is immaterial. A failed stream is not
// a valid converted archive and the caller must discard partial output.
func ConvertArchive(input io.Reader,output io.Writer)(ConversionStats,error){
 stats:=ConversionStats{Kinds:map[string]uint64{}}
 if input==nil||output==nil{return stats,errors.New("v6 conversion requires input and output")}
 reader:=bufio.NewReaderSize(input,MaxArchiveRecordBytes+2)
 writer:=bufio.NewWriterSize(output,256<<10)
 sourceHash,targetHash:=sha256.New(),sha256.New()
 var compact bytes.Buffer
 for {
  raw,err:=reader.ReadSlice('\n')
  if err==io.EOF&&len(raw)==0{break}
  if err!=nil{return stats,fmt.Errorf("record %d: incomplete or oversized source line: %w",stats.Records+1,err)}
  if len(raw)>MaxArchiveRecordBytes+1{return stats,fmt.Errorf("record %d: source line too large",stats.Records+1)}
  var original v5.Observation
  if err=json.Unmarshal(raw,&original);err!=nil{return stats,fmt.Errorf("record %d: %w",stats.Records+1,err)}
  canonical,err:=json.Marshal(original);if err!=nil{return stats,err}
  compact.Reset()
  if err=json.Compact(&compact,raw);err!=nil||!bytes.Equal(compact.Bytes(),canonical){
   return stats,fmt.Errorf("record %d: source is not canonical complete typed V5 JSON",stats.Records+1)
  }
  if original.SensorID==""||original.SensorID==v5.ValueNotKnown||original.SensorID==v5.ValueNoRecord{return stats,fmt.Errorf("record %d: invalid source identity",stats.Records+1)}
  r,err:=FromV5(original);if err!=nil{return stats,fmt.Errorf("record %d: %w",stats.Records+1,err)}
  encoded,err:=json.Marshal(r);if err!=nil{return stats,err}
  // Verify serialized wire, not only the intermediate Go structure.
  var readback Record
  if err=json.Unmarshal(encoded,&readback);err!=nil{return stats,err}
  restored,err:=ToV5(readback);if err!=nil{return stats,fmt.Errorf("record %d: %w",stats.Records+1,err)}
  restoredBytes,err:=json.Marshal(restored);if err!=nil{return stats,err}
  if !bytes.Equal(canonical,restoredBytes){return stats,fmt.Errorf("record %d: restored V5 evidence differs",stats.Records+1)}
  encoded=append(encoded,'\n')
  if _,err=writer.Write(encoded);err!=nil{return stats,err}
  sourceHash.Write(raw);targetHash.Write(encoded)
  stats.Records++;stats.SourceBytes+=uint64(len(raw));stats.V6Bytes+=uint64(len(encoded));stats.Kinds[r.Kind]++
 }
 if stats.Records==0{return stats,errors.New("v6 conversion: no source records")}
 if err:=writer.Flush();err!=nil{return stats,err}
 stats.SourceSHA256=hex.EncodeToString(sourceHash.Sum(nil))
 stats.V6SHA256=hex.EncodeToString(targetHash.Sum(nil))
 return stats,nil
}
