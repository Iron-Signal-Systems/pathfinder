package providers

import(
 "bufio"
 "context"
 "crypto/sha256"
 "strings"
 "testing"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/processing"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/source"
)
const kevRow="CVE-2026-12345,Example,Product,Vulnerability,2026-12-01,\"first line\r\nsecond \"\"quoted\"\" line\",Apply update,2026-12-15,Known,Yes,\"note, here\",CWE-79\r\n"
type kevSink struct{records []processing.Record;proof *processing.Proof}
func(s *kevSink)Stage(_ context.Context,b processing.Batch)error{s.records=append(s.records,b.Records...);return nil}
func(s *kevSink)Seal(_ context.Context,p processing.Proof)error{s.proof=&p;return nil}
func TestKEVMultilineProvenance(t *testing.T){
 header:=strings.Join(kevHeader,",")+"\r\n";raw:=header+kevRow
 j:=processing.Job{JobID:1,RetrievalID:2,CollectionID:3,ArtifactID:4,ArtifactSHA256:sha256.Sum256([]byte(raw)),OriginalBytes:int64(len(raw)),ParserProfile:KEVProfile}
 l:=processing.Limits{MaxRecordBytes:4096,MaxBatchRecords:1,MaxBatchBytes:4096,MaxRecords:100,MaxArtifactBytes:8192}
 p:=NewKEVParser();s:=&kevSink{}
 proof,e:=processing.ProcessRecords(context.Background(),j,l,strings.NewReader(raw),processing.CSVFrame,p.Parse,s)
 if e!=nil||p.Finish()!=nil||proof.Records!=2||proof.Claims!=1||len(s.records)!=2{t.Fatal(proof,e)}
 v:=s.records[1]
 if v.Line!=2||v.Offset!=int64(len(header))||v.RawBytes!=len(kevRow)||v.RawSHA256!=sha256.Sum256([]byte(kevRow))||v.Assertion.Semantic.Classification!="CISA_KEV_RANSOMWARE_KNOWN_TRIAGE_YES"||v.Assertion.Semantic.Published!=nil{t.Fatal(v)}
 meta,ok:=p.Metadata();if !ok||meta.Records!=1||meta.LatestDateAdded!="2026-12-01"{t.Fatal(meta,ok)}
}
func TestKEVRejectsMalformed(t *testing.T){
 header:=strings.Join(kevHeader,",")
 for _,row:=range []string{strings.Replace(kevRow,"Known,Yes","False,Yes",1),strings.Replace(kevRow,"Known,Yes","Known,Maybe",1),strings.Replace(kevRow,"2026-12-15","2026-11-30",1),strings.Replace(kevRow,"CVE-2026-12345","CVE-26-1",1)}{
  p:=NewKEVParser();if _,e:=p.Parse([]byte(header));e!=nil{t.Fatal(e)}
  if _,e:=p.Parse([]byte(row));e==nil||p.Finish()==nil{t.Fatal("invalid KEV row accepted")}
 }
 p:=NewKEVParser();if _,e:=p.Parse([]byte(header));e!=nil||p.Finish()==nil{t.Fatal("header-only catalog accepted",e)}
 if _,e:=p.Parse([]byte(kevRow));e!=nil{t.Fatal(e)};if _,e:=p.Parse([]byte(kevRow));e==nil||p.Finish()==nil{t.Fatal("duplicate CVE accepted")}
 p=NewKEVParser();if _,e:=p.Parse([]byte(strings.Replace(header,",forensicTriage","",1)));e==nil{t.Fatal("schema drift accepted")}
}
func TestCSVBounds(t *testing.T){
 for _,tc:=range []struct{raw string;max int}{{"\"open\n",64},{"a\"b,c\n",64},{"\"closed\"x,c\n",64},{"a\rb\n",64},{"\"long\nrecord\nmore\"",10}}{
  if _,e:=processing.CSVFrame(bufio.NewReader(strings.NewReader(tc.raw)),tc.max);e==nil{t.Fatal("accepted malformed or oversized CSV")}
 }
}
func TestCandidateBinding(t *testing.T){
 for _,v:=range append(DropCandidates(),KEVCandidate()){
  c:=source.Collection{Provider:v.Provider,Key:v.Collection,Adapter:v.Adapter.Key,Endpoint:v.Adapter.Endpoint,Enabled:true,PolicyRef:"fixture",CommercialUse:source.Allowed,Redistribution:source.Unknown,ScheduleSeconds:v.MinIntervalSeconds,RetrySeconds:v.MinIntervalSeconds,TimeoutSeconds:30,MaxBytes:1<<20,MaxExpandedBytes:1<<20}
  if e:=ValidateBinding(c,v.Profile);e!=nil{t.Fatal(e)}
  if e:=ValidateBinding(c,"wrong-profile");e==nil{t.Fatal("wrong profile accepted")}
  c.RetrySeconds=60;if e:=ValidateBinding(c,v.Profile);e==nil{t.Fatal("cadence bypass")}
 }
}
