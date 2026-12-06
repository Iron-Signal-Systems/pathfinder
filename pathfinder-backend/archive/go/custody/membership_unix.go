//go:build freebsd || linux

package custody

import (
 "bytes"
 "encoding/json"
 "io"
 "path/filepath"
 "sort"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/archivecodec"
)

const MembershipSuffix = ".archive-membership.json"
const MaxMembershipBytes = 64 << 20

type HourMembership struct {
 Hour string `json:"hour"`
 Records int64 `json:"records"`
}

func (w *wireCheck)membership()([]byte,error){
 if e:=w.finish();e!=nil{return nil,e}
 keys:=make([]int64,0,len(w.hours))
 for hour:=range w.hours{keys=append(keys,hour)}
 sort.Slice(keys,func(i,j int)bool{return keys[i]<keys[j]})
 rows:=make([]HourMembership,0,len(keys))
 for _,hour:=range keys{rows=append(rows,HourMembership{Hour:time.Unix(hour,0).UTC().Format(time.RFC3339),Records:w.hours[hour]})}
 b,e:=json.Marshal(rows);if e!=nil{return nil,e}
 if e=validateMembership(b,int64(w.count));e!=nil{return nil,e}
 return b,nil
}
func validateMembership(b []byte,records int64)error{
 if len(b)==0||len(b)>MaxMembershipBytes||records<1||records>archivecodec.MaxRecords{return ErrConflict}
 var rows []HourMembership
 d:=json.NewDecoder(bytes.NewReader(b));d.DisallowUnknownFields()
 if e:=d.Decode(&rows);e!=nil{return e}
 var extra any
 if e:=d.Decode(&extra);e!=io.EOF{return ErrConflict}
 if len(rows)==0||int64(len(rows))>records{return ErrConflict}
 var total int64
 var last time.Time
 for i,row:=range rows{
  h,e:=time.Parse(time.RFC3339,row.Hour)
  if e!=nil||h.Year()<1||h.Year()>9999||row.Hour!=h.UTC().Truncate(time.Hour).Format(time.RFC3339)||row.Records<1||row.Records>records-total||(i>0&&!h.After(last)){return ErrConflict}
  last=h;total+=row.Records
 }
 if total!=records{return ErrConflict}
 canonical,e:=json.Marshal(rows);if e!=nil{return e}
 if !bytes.Equal(canonical,b){return ErrConflict}
 return nil
}
type CatalogBundle struct {
 Key string
 ManifestText string
 CompletionText string
 ProofText string
 MembershipText string
}

// ReadCatalogBundle consumes immutable metadata only, not the cold payload.
// Runtime must provision separate read-only roots and synchronize durable
// acknowledgments before receiver retirement.
func ReadCatalogBundle(archiveRoot,completionRoot,proofRoot,key string)(CatalogBundle,error){
 var zero CatalogBundle
 if !validKey(key){return zero,ErrConflict}
 for _,root:=range []string{archiveRoot,completionRoot,proofRoot}{if e:=canonicalDir(root,0750);e!=nil{return zero,e}}
 if sameOrNested(archiveRoot,completionRoot)||sameOrNested(archiveRoot,proofRoot)||sameOrNested(completionRoot,proofRoot){return zero,ErrConflict}
 c,e:=ReadCompletion(completionRoot,key);if e!=nil{return zero,e}
 m,raw,e:=canonicalManifest(filepath.Join(archiveRoot,key[:2],key),key);if e!=nil{return zero,e}
 if sha(raw)!=c.ManifestSHA256{return zero,ErrConflict}
 pf,e:=openImmutable(filepath.Join(proofRoot,key+ProofSuffix),maxManifestBytes);if e!=nil{return zero,e};defer pf.Close()
 pb,e:=io.ReadAll(io.LimitReader(pf,maxManifestBytes+1));if e!=nil{return zero,e}
 var p Proof
 if e=json.Unmarshal(pb,&p);e!=nil{return zero,e}
 expected:=Proof{Format:ProofFormat,Key:key,ReceiptSHA256:m.ReceiptSHA256,ManifestSHA256:c.ManifestSHA256,OriginalSHA256:m.Receipt.SHA256,OriginalBytes:int64(m.Receipt.PayloadBytes),Records:int64(m.Receipt.RecordCount),EncodedSHA256:m.EncodedSHA256,EncodedBytes:m.EncodedBytes,MembershipSHA256:p.MembershipSHA256}
 if p!=expected||!validKey(p.MembershipSHA256){return zero,ErrConflict}
 canonical,e:=json.Marshal(p);if e!=nil{return zero,e}
 if !bytes.Equal(pb,canonical){return zero,ErrConflict}
 f,e:=openImmutable(filepath.Join(proofRoot,key+MembershipSuffix),MaxMembershipBytes);if e!=nil{return zero,e};defer f.Close()
 b,e:=io.ReadAll(io.LimitReader(f,MaxMembershipBytes+1));if e!=nil{return zero,e}
 if sha(b)!=p.MembershipSHA256{return zero,ErrConflict}
 if e=validateMembership(b,p.Records);e!=nil{return zero,e}
 cb,e:=json.Marshal(c);if e!=nil{return zero,e}
 return CatalogBundle{Key:key,ManifestText:string(raw),CompletionText:string(cb),ProofText:string(pb),MembershipText:string(b)},nil
}
