package providers

import(
 "bytes"
 "encoding/csv"
 "errors"
 "io"
 "slices"
 "strings"
 "time"
 "unicode/utf8"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/observable"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/processing"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/source"
)
const KEVProfile="cisa-kev-csv-v1"
func KEVCandidate()Candidate{
 return Candidate{Provider:"cisa",Collection:"kev",Profile:KEVProfile,Adapter:source.Adapter{Key:"cisa-kev-csv",Endpoint:"https://raw.githubusercontent.com/cisagov/kev-data/develop/known_exploited_vulnerabilities.csv",Snapshot:true},MinIntervalSeconds:86400,TermsURL:"https://github.com/cisagov/kev-data/blob/develop/LICENSE"}
}
var kevHeader=[]string{"cveID","vendorProject","product","vulnerabilityName","dateAdded","shortDescription","requiredAction","dueDate","knownRansomwareCampaignUse","forensicTriage","notes","cwes"}
type KEVMetadata struct{Records int64;LatestDateAdded string}
type KEVParser struct{header,failed bool;meta KEVMetadata;seen map[string]struct{}}
func NewKEVParser()*KEVParser{return &KEVParser{seen:make(map[string]struct{})}}
func validDate(s string)bool{t,e:=time.Parse("2006-01-02",s);return e==nil&&t.Year()>=1900&&t.Format("2006-01-02")==s}
func(p *KEVParser)Parse(raw []byte)(out processing.Parsed,err error){
 if p==nil||p.failed{return out,errors.New("KEV parser is terminal")}
 defer func(){if err!=nil{p.failed=true}}()
 if len(raw)==0||len(raw)>1<<20||!utf8.Valid(raw)||bytes.IndexByte(raw,0)>=0{return out,errors.New("invalid KEV record")}
 reader:=csv.NewReader(bytes.NewReader(raw));reader.FieldsPerRecord=len(kevHeader)
 row,e:=reader.Read();if e!=nil{return out,e}
 if _,e=reader.Read();e!=io.EOF{return out,errors.New("multiple logical CSV records")}
 if !p.header{
  if !slices.Equal(row,kevHeader){return out,errors.New("unexpected KEV CSV schema")}
  p.header=true;return processing.Parsed{Disposition:processing.Metadata},nil
 }
 return p.parseFields(row)
}
// Both catalog formats share the same assertion identity and semantic mapping.
func(p *KEVParser)parseFields(row []string)(out processing.Parsed,err error){
 if p.meta.Records>=100000{return out,errors.New("KEV record limit exceeded")}
 v,e:=observable.NormalizeCVE(row[0]);if e!=nil||v.Canonical()!=row[0]{return out,errors.New("invalid KEV CVE identity")}
 if _,ok:=p.seen[row[0]];ok{return out,errors.New("duplicate KEV CVE")}
 for _,i:=range []int{1,2,3,5,6}{if strings.TrimSpace(row[i])==""{return out,errors.New("missing KEV descriptive field")}}
 if !validDate(row[4])||!validDate(row[7])||row[7]<row[4]{return out,errors.New("invalid KEV calendar dates")}
 var ransomware,triage string
 switch row[8]{case "Known":ransomware="KNOWN";case "Unknown":ransomware="UNKNOWN";default:return out,errors.New("unsupported KEV ransomware status")}
 switch row[9]{case "Yes":triage="YES";case "No":triage="NO";default:return out,errors.New("unsupported KEV forensic triage status")}
 p.seen[row[0]]=struct{}{};p.meta.Records++
 if row[4]>p.meta.LatestDateAdded{p.meta.LatestDateAdded=row[4]}
 // Date-only source metadata is not an exact observation or validity time.
 // All descriptive fields, dates and notes remain available in the original
 // artifact. This mapping versions the membership and two categorical flags.
 c:=processing.Claim{Key:v.Canonical(),IdentityProfile:"kev-cve-v1",MappingProfile:"kev-membership-flags-v1",Classification:"CISA_KEV_RANSOMWARE_"+ransomware+"_TRIAGE_"+triage,Subject:v,Basis:processing.Unknown}
 return processing.Parsed{Disposition:processing.ClaimRecord,Claim:&c},nil
}
func(p *KEVParser)Finish()error{
 if p==nil||p.failed||!p.header||p.meta.Records==0{return errors.New("KEV catalog completeness not established")}
 return nil
}
// LatestDateAdded is coverage metadata, not a catalog release or freshness time.
func(p *KEVParser)Metadata()(KEVMetadata,bool){if p.Finish()!=nil{return KEVMetadata{},false};return p.meta,true}
func KEVSession()func()(processing.Parser,func()error,error){
 return func()(processing.Parser,func()error,error){p:=NewKEVParser();return p.Parse,p.Finish,nil}
}
