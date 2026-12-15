package providers

import (
 "testing"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/processing"
)
const footer = `{"type":"metadata","timestamp":1796500000,"records":1,"size":100,"copyright":"fixture copyright","terms":"fixture terms"}`
func TestDropProfiles(t *testing.T){
 for _,tc:=range []struct{profile,record,want string}{
 {DropV4Profile,`{"cidr":"192.0.2.0/24","sblid":"SBL123","rir":"arin"}`,"192.0.2.0/24"},
 {DropV6Profile,`{"cidr":"2001:db8::/32","sblid":"SBL456","rir":"ripe"}`,"2001:db8::/32"},
 }{
  p,e:=NewDropParser(tc.profile);if e!=nil{t.Fatal(e)}
  x,e:=p.Parse([]byte(tc.record));if e!=nil||x.Disposition!=processing.ClaimRecord||x.Claim.Subject.Canonical()!=tc.want||x.Claim.Basis!=processing.Unknown{t.Fatal(x,e)}
  if e=p.Finish();e==nil{t.Fatal("missing footer accepted")}
  x,e=p.Parse([]byte(footer));if e!=nil||x.Disposition!=processing.Metadata||x.Claim!=nil{t.Fatal(x,e)}
  if e=p.Finish();e!=nil{t.Fatal(e)}
  meta,ok:=p.Metadata();if !ok||meta.Records!=1||meta.GeneratedAt().Unix()!=1796500000{t.Fatal(meta,ok)}
  if _,e=p.Parse([]byte(tc.record));e==nil{t.Fatal("record after footer accepted")}
  if p.Finish()==nil{t.Fatal("trailing record did not invalidate footer proof")}
 }
}
func TestDropRejectsAmbiguity(t *testing.T){
 for _,line:=range []string{
 `{"cidr":"192.0.2.0/24","cidr":"198.51.100.0/24","sblid":"SBL1"}`,
 `{"cidr":"192.0.2.1/24","sblid":"SBL1"}`,
 `{"cidr":"2001:db8::/32","sblid":"SBL1"}`,
 `{"cidr":"192.0.2.0/24","sblid":"not-a-listing"}`,
 `{"cidr":"192.0.2.0/24","sblid":"SBL1","newField":true}`,
 `{"type":"metadata","timestamp":1796500000,"records":1,"copyright":"fixture","terms":"fixture"}`,
 `{"cidr":"192.0.2.0/24","sblid":"SBL1"} {}`,
 "<html>failure</html>",
 }{p,_:=NewDropParser(DropV4Profile);if _,e:=p.Parse([]byte(line));e==nil{t.Errorf("accepted invalid record %q",line)};if p.Finish()==nil{t.Fatal("failed parser completed")}}
}
func TestDropEmptySnapshot(t *testing.T){
 p,_:=NewDropParser(DropV4Profile)
 _,e:=p.Parse([]byte(`{"type":"metadata","timestamp":1796500000,"records":0,"copyright":"fixture","terms":"fixture"}`));if e!=nil||p.Finish()!=nil{t.Fatal(e)}
 // Empty proof does not imply removal of any previously accepted assertion.
}

func TestDropRejectsInvalidUTF8(t *testing.T){
 p,_:=NewDropParser(DropV4Profile)
 raw:=[]byte(`{"type":"metadata","timestamp":1796500000,"records":0,"copyright":"fixture","terms":"fixture"}`)
 for i:=range raw{if raw[i]=='f'{raw[i]=0xff;break}}
 if _,e:=p.Parse(raw);e==nil||p.Finish()==nil{t.Fatal("invalid UTF-8 accepted")}
}
