// Package providers defines source-specific parser contracts. The DROP
// candidates are deliberately not activated by the runtime registry yet.
package providers

import (
 "bytes"
 "encoding/json"
 "errors"
 "io"
 "regexp"
 "time"
 "unicode/utf8"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/observable"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/processing"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/source"
)

const (
 DropV4Profile = "spamhaus-drop-v4-jsonl-v1"
 DropV6Profile = "spamhaus-drop-v6-jsonl-v1"
)
type Candidate struct{
 Provider, Collection, Profile string
 Adapter source.Adapter
 MinIntervalSeconds int
 TermsURL string
}
func DropCandidates()[]Candidate{
 return []Candidate{
  {Provider:"spamhaus",Collection:"drop-v4",Profile:DropV4Profile,Adapter:source.Adapter{Key:"spamhaus-drop-v4",Endpoint:"https://www.spamhaus.org/drop/drop_v4.json",Snapshot:true},MinIntervalSeconds:86400,TermsURL:"https://www.spamhaus.org/blocklists/drop-fair-use-policy/"},
  {Provider:"spamhaus",Collection:"drop-v6",Profile:DropV6Profile,Adapter:source.Adapter{Key:"spamhaus-drop-v6",Endpoint:"https://www.spamhaus.org/drop/drop_v6.json",Snapshot:true},MinIntervalSeconds:86400,TermsURL:"https://www.spamhaus.org/blocklists/drop-fair-use-policy/"},
 }
}
var sblID=regexp.MustCompile("^SBL[0-9]{1,24}$")
type DropMetadata struct {
 Timestamp int64
 Records int64
 Copyright,Terms string
}
// DropParser owns exactly one artifact. It is never shared across workers
// or reused across retries. Provider footer times are source generation
// metadata, not observation timestamps or validity claims.
type DropParser struct{
 family int
 records int64
 footer *DropMetadata
 failed bool
}
func NewDropParser(profile string)(*DropParser,error){
 switch profile{
 case DropV4Profile:return &DropParser{family:4},nil
 case DropV6Profile:return &DropParser{family:6},nil
 default:return nil,errors.New("unknown DROP parser profile")
 }
}
// decodeObject rejects duplicate keys, trailing JSON, unknown structures and
// non-object records. A provider schema change must fail closed.
func decodeObject(line []byte)(map[string]json.RawMessage,error){
 if len(line)==0||len(line)>65536||!utf8.Valid(line){return nil,errors.New("invalid DROP record size")}
 d:=json.NewDecoder(bytes.NewReader(line))
 first,e:=d.Token();if e!=nil||first!=json.Delim('{'){return nil,errors.New("DROP record must be an object")}
 out:=make(map[string]json.RawMessage)
 for d.More(){
  k,e:=d.Token();if e!=nil{return nil,e};key,ok:=k.(string);if !ok||len(out)>=16{return nil,errors.New("invalid DROP record key")}
  if _,ok:=out[key];ok{return nil,errors.New("duplicate DROP field")}
  var v json.RawMessage;if e=d.Decode(&v);e!=nil{return nil,e};out[key]=v
 }
 if end,e:=d.Token();e!=nil||end!=json.Delim('}'){return nil,errors.New("invalid DROP record end")}
 var extra json.RawMessage;if e=d.Decode(&extra);e!=io.EOF{return nil,errors.New("trailing DROP record content")}
 return out,nil
}
func stringField(m map[string]json.RawMessage,k string,max int)(string,error){
 var v string;b,ok:=m[k];if !ok||json.Unmarshal(b,&v)!=nil||len(v)<1||len(v)>max{return "",errors.New("invalid DROP string field")};return v,nil
}
func intField(m map[string]json.RawMessage,k string)(int64,error){
 var v *int64;b,ok:=m[k];if !ok||json.Unmarshal(b,&v)!=nil||v==nil||*v<0{return 0,errors.New("invalid DROP numeric field")};return *v,nil
}
func (p *DropParser)Parse(line []byte)(out processing.Parsed,err error){
 if p==nil||p.failed{return out,errors.New("DROP parser is terminal")}
 if p.footer!=nil{p.failed=true;return out,errors.New("DROP record after terminal footer")}
 defer func(){if err!=nil{p.failed=true}}()
 fields,e:=decodeObject(line);if e!=nil{return out,e}
 if _,ok:=fields["type"];ok{
  typ,e:=stringField(fields,"type",32);if e!=nil||typ!="metadata"{return out,errors.New("unsupported DROP record type")}
  for k:=range fields{switch k{case "type","timestamp","records","size","copyright","terms":default:return out,errors.New("unknown DROP metadata field")}}
  ts,e:=intField(fields,"timestamp");if e!=nil||ts<946684800||ts>253402300799{return out,errors.New("invalid DROP generation time")}
  n,e:=intField(fields,"records");if e!=nil||n!=p.records{return out,errors.New("DROP footer count mismatch")}
  if _,ok:=fields["size"];ok{if _,e=intField(fields,"size");e!=nil{return out,e}}
  copyright,e:=stringField(fields,"copyright",4096);if e!=nil{return out,e}
  terms,e:=stringField(fields,"terms",4096);if e!=nil{return out,e}
  p.footer=&DropMetadata{ts,n,copyright,terms}
  return processing.Parsed{Disposition:processing.Metadata},nil
 }
 for k:=range fields{switch k{case "cidr","sblid","rir":default:return out,errors.New("unknown DROP range field")}}
 cidr,e:=stringField(fields,"cidr",80);if e!=nil{return out,e}
 id,e:=stringField(fields,"sblid",32);if e!=nil||!sblID.MatchString(id){return out,errors.New("invalid DROP source reference")}
 if _,ok:=fields["rir"];ok{if _,e=stringField(fields,"rir",32);e!=nil{return out,e}}
 v,e:=observable.NormalizeNetwork(cidr);if e!=nil{return out,e}
 prefix,ok:=v.Prefix();if !ok||(p.family==4)!=prefix.Addr().Is4(){return out,errors.New("DROP address family mismatch")}
 p.records++
 if p.records>1000000{return out,errors.New("DROP record ceiling exceeded")}
 // SBL identity and prefix distinguish independent provider listings.
 // RIR and all raw fields remain available in the original artifact.
 c:=processing.Claim{Key:id+":"+v.Canonical(),IdentityProfile:"drop-sbl-prefix-v1",MappingProfile:"drop-advisory-range-v1",Classification:"PROVIDER_REPORTED_DROP_RANGE",Subject:v,Basis:processing.Unknown}
 return processing.Parsed{Disposition:processing.ClaimRecord,Claim:&c},nil
}
func(p *DropParser)Finish()error{
 if p==nil||p.failed||p.footer==nil||p.footer.Records!=p.records{return errors.New("DROP snapshot footer not proven")}
 return nil
}
func(p *DropParser)Metadata()(DropMetadata,bool){
 if p.Finish()!=nil{return DropMetadata{},false};return *p.footer,true
}
func(m DropMetadata)GeneratedAt()time.Time{return time.Unix(m.Timestamp,0).UTC()}
