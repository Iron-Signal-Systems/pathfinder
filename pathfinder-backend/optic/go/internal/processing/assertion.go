// Package processing defines versioned source-to-intelligence staging.
package processing

import (
 "crypto/sha256"
 "encoding/json"
 "errors"
 "regexp"
 "strings"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/observable"
)

const SemanticProfile = "optic-assertion-v1"
type ValidityBasis string
const (
 Unknown ValidityBasis = "UNKNOWN"
 Provider ValidityBasis = "PROVIDER"
 LocalPolicy ValidityBasis = "LOCAL_POLICY"
)
type Claim struct {
 Key, IdentityProfile, MappingProfile, Classification string
 Subject observable.Value
 FirstSeen, LastSeen, Published, ValidFrom, ValidUntil *time.Time
 Basis ValidityBasis
 PolicyVersion string
}
type AssertionIdentity struct {
 CollectionID int64
 IdentityProfile, Key string
}
// Semantic is the exact versioned value used for comparison and persistence.
// A hash is an accelerator; equal hashes still require exact semantic equality.
type Semantic struct {
 Profile, MappingProfile, Classification string
 Subject observable.Identity
 FirstSeen, LastSeen, Published, ValidFrom, ValidUntil *time.Time
 Basis ValidityBasis
 PolicyVersion string
}
type Assertion struct {
 Identity AssertionIdentity
 Semantic Semantic
 SHA256 [32]byte
}
var token=regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$")
func validKey(s string)bool{
 if len(s)<1||len(s)>512||strings.TrimSpace(s)!=s{return false}
 for i:=0;i<len(s);i++{if s[i]<33||s[i]>126{return false}}
 return true
}
func stamp(p *time.Time)(*time.Time,error){
 if p==nil{return nil,nil}
 if p.IsZero()||p.Year()<1||p.Year()>9999||p.Nanosecond()%1000!=0{return nil,errors.New("timestamp must be explicit and PostgreSQL microsecond-exact")}
 t:=p.UTC();return &t,nil
}
func NewAssertion(collection int64,c Claim)(Assertion,error){
 var out Assertion
 if collection<1||!validKey(c.Key)||!token.MatchString(c.IdentityProfile)||!token.MatchString(c.MappingProfile)||!token.MatchString(c.Classification)||c.Subject.Kind()==""{return out,errors.New("invalid assertion identity or subject")}
 s:=Semantic{Profile:SemanticProfile,MappingProfile:c.MappingProfile,Classification:c.Classification,Subject:c.Subject.Identity(),Basis:c.Basis,PolicyVersion:c.PolicyVersion}
 src:=[]*time.Time{c.FirstSeen,c.LastSeen,c.Published,c.ValidFrom,c.ValidUntil}
 dst:=[]**time.Time{&s.FirstSeen,&s.LastSeen,&s.Published,&s.ValidFrom,&s.ValidUntil}
 for i,p:=range src{v,e:=stamp(p);if e!=nil{return out,e};*dst[i]=v}
 if s.FirstSeen!=nil&&s.LastSeen!=nil&&s.FirstSeen.After(*s.LastSeen){return out,errors.New("reversed source observation times")}
 if s.ValidFrom!=nil&&s.ValidUntil!=nil&&!s.ValidFrom.Before(*s.ValidUntil){return out,errors.New("invalid validity interval")}
 switch s.Basis{
 case Unknown:if s.ValidFrom!=nil||s.ValidUntil!=nil||s.PolicyVersion!=""{return out,errors.New("unknown validity must remain unknown")}
 case Provider:if (s.ValidFrom==nil&&s.ValidUntil==nil)||s.PolicyVersion!=""{return out,errors.New("provider validity requires provider time")}
 case LocalPolicy:if s.ValidFrom==nil||s.ValidUntil==nil||!token.MatchString(s.PolicyVersion){return out,errors.New("local validity requires interval and policy version")}
 default:return out,errors.New("invalid validity basis")
 }
 data,e:=json.Marshal(s);if e!=nil{return out,e}
 return Assertion{AssertionIdentity{collection,c.IdentityProfile,c.Key},s,sha256.Sum256(data)},nil
}
type Change string
const (
 New Change="NEW"
 Unchanged Change="UNCHANGED"
 Revised Change="REVISED"
)
// Compare accepts only the same source assertion identity. It does not
// select the current revision: ordering and locking belong to the writer.
func Compare(previous *Assertion,next Assertion)(Change,error){
 if next.Identity.CollectionID<1||next.Semantic.Profile!=SemanticProfile{return "",errors.New("invalid next assertion")}
 b,e:=json.Marshal(next.Semantic);if e!=nil||sha256.Sum256(b)!=next.SHA256{return "",errors.New("next semantic digest mismatch")}
 if previous==nil{return New,nil}
 if previous.Identity!=next.Identity{return "",errors.New("assertion identity mismatch")}
 a,e:=json.Marshal(previous.Semantic);if e!=nil||sha256.Sum256(a)!=previous.SHA256{return "",errors.New("previous semantic digest mismatch")}
 if previous.SHA256==next.SHA256{
  if string(a)!=string(b){return "",errors.New("semantic digest collision")}
  return Unchanged,nil
 }
 return Revised,nil
}
