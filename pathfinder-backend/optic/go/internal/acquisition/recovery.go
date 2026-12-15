package acquisition

import (
 "bytes"
 "context"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"
)

// ReceiptStore holds immutable terminal receipts in a private, provisioned
// OPTIC runtime directory. It is not a replacement for the database journal.
// Unattributed artifacts must never be inferred to belong to an attempt.
type ReceiptStore struct { Dir string }
type TerminalReceipt struct { Attempt Attempt; Outcome Outcome }
const maxReceiptBytes = 64 << 10

func (s ReceiptStore) path(id [16]byte)(string,error){
 if id==[16]byte{}||!filepath.IsAbs(s.Dir){return "",errors.New("invalid receipt identity or directory")}
 st,e:=os.Lstat(s.Dir);if e!=nil{return "",e};if !st.IsDir()||st.Mode().Perm()&0077!=0{return "",errors.New("receipt directory is not private")}
 return filepath.Join(s.Dir,hex.EncodeToString(id[:])+".json"),nil
}
func validReceipt(r TerminalReceipt)bool{
 a,o:=r.Attempt,r.Outcome
 return a.ID!=[16]byte{}&&!a.StartedAt.IsZero()&&!o.CompletedAt.IsZero()&&!o.CompletedAt.Before(a.StartedAt)&&a.Collection.CredentialRef==""&&((o.Artifact!=nil&&o.FailureClass==""&&o.Artifact.OriginalBytes>=0&&o.Artifact.OriginalBytes<=a.Collection.MaxBytes&&o.Artifact.StoredBytes>0&&o.Artifact.StoredBytes<=2<<30)||(o.Artifact==nil&&o.FailureClass=="ACQUISITION_OR_CUSTODY_FAILED"))
}
func (s ReceiptStore) Save(r TerminalReceipt)error{
 if !validReceipt(r){return errors.New("invalid terminal receipt")}
 p,e:=s.path(r.Attempt.ID);if e!=nil{return e};data,e:=json.Marshal(r);if e!=nil{return e};if len(data)>maxReceiptBytes{return errors.New("oversized terminal receipt")}
 f,e:=os.CreateTemp(s.Dir,".receipt-");if e!=nil{return e};defer os.Remove(f.Name());defer f.Close()
 if _,e=f.Write(data);e!=nil{return e};if e=f.Sync();e!=nil{return e};if e=f.Close();e!=nil{return e}
 if e=os.Link(f.Name(),p);e!=nil{if !os.IsExist(e){return e};old,e:=s.Load(r.Attempt.ID);if e!=nil{return e};encoded,e:=json.Marshal(old);if e!=nil||!bytes.Equal(encoded,data){return errors.New("terminal receipt conflict")}}
 return s.sync()
}
func (s ReceiptStore) Load(id [16]byte)(TerminalReceipt,error){
 var r TerminalReceipt
 p,e:=s.path(id);if e!=nil{return r,e};st,e:=os.Lstat(p);if e!=nil{return r,e};if !st.Mode().IsRegular()||st.Mode().Perm()&0077!=0||st.Size()>maxReceiptBytes{return r,errors.New("invalid receipt file")}
 f,e:=os.Open(p);if e!=nil{return r,e};defer f.Close();data,e:=io.ReadAll(io.LimitReader(f,maxReceiptBytes+1));if e!=nil{return r,e};if len(data)>maxReceiptBytes{return r,errors.New("oversized terminal receipt")}
 d:=json.NewDecoder(bytes.NewReader(data));d.DisallowUnknownFields();if e=d.Decode(&r);e!=nil{return TerminalReceipt{},e};canonical,e:=json.Marshal(r);if e!=nil||!bytes.Equal(canonical,data)||r.Attempt.ID!=id||!validReceipt(r){return TerminalReceipt{},errors.New("invalid terminal receipt content")};return r,nil
}
func(s ReceiptStore)sync()error{f,e:=os.Open(s.Dir);if e!=nil{return e};defer f.Close();return f.Sync()}

// Replay requires exclusive recovery ownership and independent verification of
// the preserved artifact. It does not remove evidence, fetch again, or infer
// a successful retrieval from an artifact filename alone.
func(s ReceiptStore)Replay(ctx context.Context,id [16]byte,j Journal,verify func(context.Context,TerminalReceipt)error)error{
 if j==nil||verify==nil{return errors.New("missing recovery authority")};r,e:=s.Load(id);if e!=nil{return e};if r.Outcome.Artifact!=nil{if e=verify(ctx,r);e!=nil{return e}};return j.Finish(ctx,r.Attempt,r.Outcome)
}
