package providers

import (
 "crypto/sha256"
 "strings"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/processing"
)
const kevJSONRecord=`{"cveID":"CVE-2026-12345","vendorProject":"Example","product":"Product","vulnerabilityName":"Vulnerability","dateAdded":"2026-12-01","shortDescription":"description","requiredAction":"Apply update","dueDate":"2026-12-15","knownRansomwareCampaignUse":"Known","forensicTriage":"Yes","notes":"note","cwes":["CWE-79"]}`
func kevJSONFixture(records string,count string)string{
 return "{\n \"title\":\"fixture\",\"catalogVersion\":\"2026.12.02\",\"dateReleased\":\"2026-12-02T14:00:00.1234Z\",\"count\":"+count+",\"vulnerabilities\":[\n "+records+"\n ]\n}\n"
}
var kevRetrieved=time.Date(2026,12,3,0,0,0,0,time.UTC)
func TestKEVJSONExactProvenanceAndCSVParity(t *testing.T){
 raw:=kevJSONFixture(kevJSONRecord,"1")
 c,e:=ParseKEVJSON(strings.NewReader(raw),kevRetrieved,MaxKEVJSONBytes,100);if e!=nil{t.Fatal(e)}
 if c.Version!="2026.12.02"||c.Metadata.Count!=1||c.Metadata.CoverageDate!="2026-12-01"||c.Metadata.ReleasedAt==nil||c.Metadata.ReleasedAt.Nanosecond()!=123400000||c.OriginalBytes!=int64(len(raw))||c.ArtifactSHA256!=sha256.Sum256([]byte(raw))||len(c.Records)!=1{t.Fatal(c)}
 r:=c.Records[0];if r.Ordinal!=1||r.Offset!=int64(strings.Index(raw,kevJSONRecord))||r.RawBytes!=len(kevJSONRecord)||r.RawSHA256!=sha256.Sum256([]byte(kevJSONRecord)){t.Fatal(r)}
 p:=NewKEVParser();if _,e=p.Parse([]byte(strings.Join(kevHeader,",")));e!=nil{t.Fatal(e)}
 csv,e:=p.Parse([]byte(kevRow));if e!=nil{t.Fatal(e)}
 a,e:=processing.NewAssertion(1,*csv.Claim);if e!=nil{t.Fatal(e)}
 b,e:=processing.NewAssertion(1,r.Claim);if e!=nil{t.Fatal(e)}
 if change,e:=processing.Compare(&a,b);e!=nil||change!=processing.Unchanged{t.Fatal(change,e)}
 if len(Candidates())!=3{t.Fatal("offline JSON candidate became active")}
}
func TestKEVJSONRejectsInvalidCatalogs(t *testing.T){
 raw:=kevJSONFixture(kevJSONRecord,"1")
 for name,bad:=range map[string]string{
  "empty":kevJSONFixture("","0"),
  "count mismatch":kevJSONFixture(kevJSONRecord,"2"),
  "duplicate CVE":kevJSONFixture(kevJSONRecord+","+kevJSONRecord,"2"),
  "duplicate root":strings.Replace(raw,`"count":1`,`"count":1,"count":1`,1),
  "duplicate row":strings.Replace(raw,`"product":"Product"`,`"product":"Product","product":"Product"`,1),
  "unknown root":strings.Replace(raw,`"count":1`,`"extra":true,"count":1`,1),
  "unknown row":strings.Replace(raw,`"product":"Product"`,`"product":"Product","extra":true`,1),
  "missing flag":strings.Replace(raw,`"forensicTriage":"Yes",`,"",1),
  "null flag":strings.Replace(raw,`"forensicTriage":"Yes"`,`"forensicTriage":null`,1),
  "invalid flag":strings.Replace(raw,`"forensicTriage":"Yes"`,`"forensicTriage":"Maybe"`,1),
  "invalid CWE":strings.Replace(raw,"CWE-79","not-cwe",1),
  "future release":strings.Replace(raw,"2026-12-02T","2026-12-04T",1),
  "future coverage":strings.Replace(raw,"2026-12-01","2026-12-03",1),
  "precision":strings.Replace(raw,".1234Z",".1234567Z",1),
  "truncated":raw[:len(raw)-3],
  "trailing":raw+"{}",
  "invalid UTF8":strings.Replace(raw,"Example",string([]byte{0xff}),1),
 }{t.Run(name,func(t *testing.T){c,e:=ParseKEVJSON(strings.NewReader(bad),kevRetrieved,MaxKEVJSONBytes,100);if e==nil||len(c.Records)!=0||c.Metadata.ReleasedAt!=nil{t.Fatal("invalid or partial catalog accepted",c,e)}})}
 if _,e:=ParseKEVJSON(strings.NewReader(raw),kevRetrieved,int64(len(raw)-1),100);e==nil{t.Fatal("artifact byte limit ignored")}
 if _,e:=ParseKEVJSON(strings.NewReader(kevJSONFixture(kevJSONRecord+","+strings.Replace(kevJSONRecord,"12345","12346",1),"2")),kevRetrieved,MaxKEVJSONBytes,1);e==nil{t.Fatal("record limit ignored")}
}
func TestKEVJSONMetadataOrderIndependent(t *testing.T){
 raw:="{\"vulnerabilities\":["+kevJSONRecord+"],\"count\":1,\"dateReleased\":\"2026-12-02T14:00:00Z\",\"catalogVersion\":\"2026.12.02\"}"
 if c,e:=ParseKEVJSON(strings.NewReader(raw),kevRetrieved,MaxKEVJSONBytes,100);e!=nil||c.Metadata.Count!=1{t.Fatal(c,e)}
}
