package providers

import (
 "bytes"
 "crypto/sha256"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "regexp"
 "strings"
 "time"
 "unicode/utf8"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/processing"
)

// KEVJSONProfile is an offline candidate, deliberately not an enabled
// adapter. JSON and CSV represent the same authoritative collection.
const KEVJSONProfile = "cisa-kev-json-v1"
const KEVJSONEndpoint = "https://raw.githubusercontent.com/cisagov/kev-data/develop/known_exploited_vulnerabilities.json"
const MaxKEVJSONBytes = 16 << 20
const MaxKEVJSONRecordBytes = 64 << 10

type KEVJSONRecord struct {
 Ordinal int64
 Offset int64
 RawBytes int
 RawSHA256 [32]byte
 Claim processing.Claim
}
type KEVJSONCatalog struct {
 Version string
 Metadata processing.ProviderMetadata
 ArtifactSHA256 [32]byte
 OriginalBytes int64
 Records []KEVJSONRecord
}

var kevCWE = regexp.MustCompile("^CWE-[0-9]+$")

// ParseKEVJSON validates a bounded complete original catalog. No partial
// results escape on failure. Offsets point to exact JSON object bytes in
// the original artifact, not reconstructed JSON or synthetic CSV.
func ParseKEVJSON(r io.Reader, retrievedAt time.Time, maxBytes int64, maxRecords int) (KEVJSONCatalog,error) {
 fail:=func(msg string)(KEVJSONCatalog,error){return KEVJSONCatalog{},errors.New(msg)}
 if r==nil||retrievedAt.IsZero()||maxBytes<1||maxBytes>MaxKEVJSONBytes||maxRecords<1||maxRecords>100000{return fail("invalid KEV JSON bounds")}
 raw,e:=io.ReadAll(io.LimitReader(r,maxBytes+1));if e!=nil{return KEVJSONCatalog{},e}
 if len(raw)==0||int64(len(raw))>maxBytes||!utf8.Valid(raw)||bytes.IndexByte(raw,0)>=0{return fail("invalid KEV JSON artifact")}
 d:=json.NewDecoder(bytes.NewReader(raw))
 if t,e:=d.Token();e!=nil||t!=json.Delim('{'){return fail("KEV JSON catalog must be an object")}
 fields:=map[string]bool{}
 p:=NewKEVParser();p.header=true
 var result KEVJSONCatalog
 var declared int64
 for d.More(){
  t,e:=d.Token();if e!=nil{return KEVJSONCatalog{},e}
  key,ok:=t.(string);if !ok||fields[key]{return fail("duplicate or invalid KEV JSON catalog field")}
  fields[key]=true
  switch key{
  case "title","catalogVersion","dateReleased":
   var value *string
   if e=d.Decode(&value);e!=nil||value==nil||len(*value)>4096||strings.TrimSpace(*value)==""{return fail("invalid KEV JSON catalog metadata")}
   switch key{
   case "catalogVersion":
    if len(*value)>128||strings.TrimSpace(*value)!=*value{return fail("invalid KEV catalog version")}
    result.Version=*value
   case "dateReleased":
    stamp,e:=time.Parse(time.RFC3339Nano,*value)
    if e!=nil||!strings.HasSuffix(*value,"Z")||stamp.Year()<1900||stamp.Nanosecond()%1000!=0||stamp.After(retrievedAt){return fail("invalid or future KEV catalog release")}
    result.Metadata.ReleasedAt=&stamp
   }
  case "count":
   var count *int64
   if e=d.Decode(&count);e!=nil||count==nil||*count<1||*count>int64(maxRecords){return fail("invalid KEV JSON advertised count")}
   declared=*count
  case "vulnerabilities":
   if t,e=d.Token();e!=nil||t!=json.Delim('['){return fail("KEV vulnerabilities must be an array")}
   for d.More(){
    if len(result.Records)>=maxRecords{return fail("KEV JSON record ceiling exceeded")}
    var record json.RawMessage
    if e=d.Decode(&record);e!=nil{return KEVJSONCatalog{},e}
    if len(record)==0||len(record)>MaxKEVJSONRecordBytes{return fail("KEV JSON record size exceeded")}
    end:=d.InputOffset();start:=end-int64(len(record))
    if start<0||end>int64(len(raw))||!bytes.Equal(raw[start:end],record){return fail("KEV JSON provenance mismatch")}
    row,e:=kevJSONFields(record);if e!=nil{return KEVJSONCatalog{},fmt.Errorf("KEV JSON record %d: %w",len(result.Records)+1,e)}
    parsed,e:=p.parseFields(row);if e!=nil{return KEVJSONCatalog{},fmt.Errorf("KEV JSON record %d: %w",len(result.Records)+1,e)}
    result.Records=append(result.Records,KEVJSONRecord{Ordinal:int64(len(result.Records)+1),Offset:start,RawBytes:len(record),RawSHA256:sha256.Sum256(record),Claim:*parsed.Claim})
   }
   if t,e=d.Token();e!=nil||t!=json.Delim(']'){return fail("invalid KEV JSON array end")}
  default:return fail("unknown KEV JSON catalog field")
  }
 }
 if t,e:=d.Token();e!=nil||t!=json.Delim('}'){return fail("invalid KEV JSON catalog end")}
 var extra json.RawMessage
 if e=d.Decode(&extra);e!=io.EOF{return fail("trailing KEV JSON catalog content")}
 if !fields["catalogVersion"]||!fields["dateReleased"]||!fields["count"]||!fields["vulnerabilities"]||p.Finish()!=nil||declared!=p.meta.Records{return fail("KEV JSON catalog completeness not established")}
 if p.meta.LatestDateAdded>result.Metadata.ReleasedAt.UTC().Format("2006-01-02"){return fail("KEV coverage date follows release")}
 result.Metadata.Count=declared
 result.Metadata.CoverageDate=p.meta.LatestDateAdded
 result.OriginalBytes=int64(len(raw));result.ArtifactSHA256=sha256.Sum256(raw)
 return result,nil
}

// CISA permits omission of some fields in its public schema. This strict
// profile requires both flags for parity with the approved CSV mapping;
// absence must never silently become a negative claim.
func kevJSONFields(raw []byte)([]string,error){
 d:=json.NewDecoder(bytes.NewReader(raw))
 if t,e:=d.Token();e!=nil||t!=json.Delim('{'){return nil,errors.New("KEV JSON vulnerability must be an object")}
 row:=make([]string,len(kevHeader));seen:=map[string]bool{}
 for d.More(){
  t,e:=d.Token();if e!=nil{return nil,e};key,ok:=t.(string)
  if !ok||seen[key]{return nil,errors.New("duplicate KEV JSON vulnerability field")}
  seen[key]=true
  index:=-1
  for i,name:=range kevHeader{if key==name{index=i;break}}
  if index<0{return nil,errors.New("unknown KEV JSON vulnerability field")}
  if key=="cwes"{
   var values []string
   if e=d.Decode(&values);e!=nil||values==nil||len(values)>256{return nil,errors.New("invalid KEV CWE array")}
   for _,value:=range values{if len(value)>64||!kevCWE.MatchString(value){return nil,errors.New("invalid KEV CWE code")}}
   row[index]=strings.Join(values,",")
  }else{
   var value *string
   if e=d.Decode(&value);e!=nil||value==nil||strings.IndexByte(*value,0)>=0{return nil,errors.New("invalid KEV JSON vulnerability value")}
   row[index]=*value
  }
 }
 if t,e:=d.Token();e!=nil||t!=json.Delim('}'){return nil,errors.New("invalid KEV JSON vulnerability end")}
 for _,name:=range kevHeader[:10]{if !seen[name]{return nil,errors.New("missing required KEV JSON field: "+name)}}
 return row,nil
}
