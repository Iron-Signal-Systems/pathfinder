package processing

import(
 "context"
 "crypto/sha256"
 "errors"
 "reflect"
 "strings"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/observable"
)
func fixtureClaim(t *testing.T)Claim{
 t.Helper();v,e:=observable.NormalizeDomain("EXAMPLE.ORG.");if e!=nil{t.Fatal(e)}
 return Claim{Key:"provider-key",IdentityProfile:"fixture-id-v1",MappingProfile:"fixture-map-v1",Classification:"TEST_ASSERTION",Subject:v,Basis:Unknown}
}
func TestAssertionIdentity(t *testing.T){
 c:=fixtureClaim(t);a,e:=NewAssertion(1,c);if e!=nil{t.Fatal(e)}
 b,e:=NewAssertion(1,c);if e!=nil{t.Fatal(e)}
 if d,e:=Compare(&a,b);e!=nil||d!=Unchanged{t.Fatal(d,e)}
 if d,e:=Compare(nil,a);e!=nil||d!=New{t.Fatal(d,e)}
 c.Classification="CHANGED";b,e=NewAssertion(1,c);if e!=nil{t.Fatal(e)}
 if d,e:=Compare(&a,b);e!=nil||d!=Revised{t.Fatal(d,e)}
 other,e:=NewAssertion(2,c);if e!=nil{t.Fatal(e)}
 if _,e=Compare(&a,other);e==nil{t.Fatal("collapsed independent source claims")}
 b.SHA256=a.SHA256;if _,e=Compare(&a,b);e==nil{t.Fatal("accepted invalid semantic digest")}
}
func TestValidity(t *testing.T){
 c:=fixtureClaim(t);start:=time.Date(2026,12,6,0,0,0,0,time.FixedZone("test",-18000));end:=start.Add(time.Hour)
 c.ValidFrom=&start;if _,e:=NewAssertion(1,c);e==nil{t.Fatal("invented unknown validity")}
 c.Basis=LocalPolicy;c.ValidUntil=&end;if _,e:=NewAssertion(1,c);e==nil{t.Fatal("missing policy")}
 c.PolicyVersion="local-v1";a,e:=NewAssertion(1,c);if e!=nil||a.Semantic.ValidFrom.Location()!=time.UTC{t.Fatal(a,e)}
 start=start.Add(2*time.Hour);if a.Semantic.ValidFrom.Equal(start){t.Fatal("aliased timestamp")}
 if _,e=NewAssertion(1,c);e==nil{t.Fatal("reversed validity")}
 c=fixtureClaim(t);ns:=end.Add(time.Nanosecond);c.Published=&ns;if _,e=NewAssertion(1,c);e==nil{t.Fatal("accepted sub-microsecond timestamp")}
}
type memorySink struct{batches []Batch;sealed *Proof;failAt int}
func(s *memorySink)Stage(_ context.Context,b Batch)error{
 if s.failAt>0&&len(s.batches)+1==s.failAt{return errors.New("stage failed")}
 data,e:=body(b);if e!=nil||len(data)!=b.PayloadBytes||sha256.Sum256(data)!=b.SHA256{return errors.New("invalid batch receipt")}
 s.batches=append(s.batches,b);return nil
}
func(s *memorySink)Seal(_ context.Context,p Proof)error{s.sealed=&p;return nil}
func fixtureJob(raw string)Job{return Job{JobID:1,RetrievalID:2,CollectionID:3,ArtifactID:4,ArtifactSHA256:sha256.Sum256([]byte(raw)),OriginalBytes:int64(len(raw)),ParserProfile:"fixture-v1"}}
func limits()Limits{return Limits{MaxRecordBytes:256,MaxBatchRecords:2,MaxBatchBytes:4096,MaxRecords:100,MaxArtifactBytes:8192}}
func parser(t *testing.T)Parser{
 return func(line []byte)(Parsed,error){
  s:=string(line);if strings.HasPrefix(s,"#")||s==""{return Parsed{Disposition:Metadata},nil}
  v,e:=observable.NormalizeDomain(s);if e!=nil{return Parsed{},e}
  c:=fixtureClaim(t);c.Subject=v;c.Key=v.Canonical()
  // The framing layer protects the exact original bytes from mutation.
  line[0]='X'
  return Parsed{Disposition:ClaimRecord,Claim:&c},nil
 }
}
func TestDeterministicBatches(t *testing.T){
 raw:="#fixture\r\nEXAMPLE.ORG.\r\nexample.org\nother.org";j:=fixtureJob(raw)
 a,b:=&memorySink{},&memorySink{}
 p,e:=ProcessLines(context.Background(),j,limits(),strings.NewReader(raw),parser(t),a);if e!=nil{t.Fatal(e)}
 q,e:=ProcessLines(context.Background(),j,limits(),strings.NewReader(raw),parser(t),b);if e!=nil||!reflect.DeepEqual(a,b)||p!=q{t.Fatal("nondeterministic replay",e)}
 if p.Records!=4||p.Claims!=3||p.MetadataRecords!=1||p.Batches!=2||p.Bytes!=int64(len(raw))||a.sealed==nil{t.Fatal(p)}
 rec:=a.batches[0].Records[1];if rec.Line!=2||rec.Offset!=10||rec.RawSHA256!=sha256.Sum256([]byte("EXAMPLE.ORG.\r\n")){t.Fatal(rec)}
 if d,e:=Compare(rec.Assertion,*a.batches[1].Records[0].Assertion);e!=nil||d!=Unchanged{t.Fatal(d,e)}
}
func TestProcessingFailuresNeverSeal(t *testing.T){
 for _,tc:=range []struct{name,raw string;edit func(*Job,*Limits);failAt int}{
 {"malformed late record","a.org\nb.org\nc.org\n*.bad\n",nil,0},
 {"digest mismatch","a.org\nb.org\nc.org\n",func(j *Job,l *Limits){j.ArtifactSHA256=[32]byte{}},0},
 {"length mismatch","a.org\n",func(j *Job,l *Limits){j.OriginalBytes++},0},
 {"excess bytes","a.org\n",func(j *Job,l *Limits){j.OriginalBytes--},0},
 {"record limit","a.org\nb.org\n",func(j *Job,l *Limits){l.MaxRecords=1},0},
 {"line limit","a.org\n",func(j *Job,l *Limits){l.MaxRecordBytes=3},0},
 {"stage failure","a.org\nb.org\nc.org\n",nil,1},
 }{t.Run(tc.name,func(t *testing.T){j,l:=fixtureJob(tc.raw),limits();if tc.edit!=nil{tc.edit(&j,&l)};s:=&memorySink{failAt:tc.failAt};if _,e:=ProcessLines(context.Background(),j,l,strings.NewReader(tc.raw),parser(t),s);e==nil||s.sealed!=nil{t.Fatal("invalid stream sealed",e)}})}
}
func TestEmptyAndByteBound(t *testing.T){
 raw:="";s:=&memorySink{}
 p,e:=ProcessLines(context.Background(),fixtureJob(raw),limits(),strings.NewReader(raw),parser(t),s);if e!=nil||p.Batches!=0||p.Records!=0||s.sealed==nil{t.Fatal(p,e)}
 // Empty stream proof is not authority to accept an empty snapshot.
 raw="a.org\nb.org\nc.org\n";l:=limits();l.MaxBatchRecords=10;l.MaxBatchBytes=1800;s=&memorySink{}
 p,e=ProcessLines(context.Background(),fixtureJob(raw),l,strings.NewReader(raw),parser(t),s);if e!=nil||p.Batches<2{t.Fatal(p,e)}
 for _,b:=range s.batches{if b.PayloadBytes>l.MaxBatchBytes{t.Fatal("payload exceeded bound")}}
}
