package sensoringest

import (
 "bytes"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "os"
 "path/filepath"
 "time"
)

const MixedSuffix=".mixed"
const mixedProofFormat="pathfinder-retention-b-mixed-v1"

type MixedDisposition struct{
 Format string `json:"format"`
 ReceiptSHA256 string `json:"receipt_sha256"`
 Floor time.Time `json:"floor"`
 RetainedRecords int `json:"retained_records"`
 ExpiredRecords int `json:"expired_records"`
 OrdinalSHA256 string `json:"ordinal_sha256"`
}

func NewMixedDisposition(r ReadyReceipt,floor time.Time,retained,expired int,digest string)(MixedDisposition,error){
 raw,e:=json.Marshal(r);if e!=nil{return MixedDisposition{},e}
 h:=sha256.Sum256(raw)
 d:=MixedDisposition{Format:mixedProofFormat,ReceiptSHA256:hex.EncodeToString(h[:]),Floor:floor.UTC(),RetainedRecords:retained,ExpiredRecords:expired,OrdinalSHA256:digest}
 if e=d.validate(r);e!=nil{return MixedDisposition{},e};return d,nil
}
func(d MixedDisposition)validate(r ReadyReceipt)error{
 raw,e:=json.Marshal(r);if e!=nil{return e};h:=sha256.Sum256(raw)
 if d.Format!=mixedProofFormat||d.ReceiptSHA256!=hex.EncodeToString(h[:])||!r.HasObservedRange()||d.Floor.IsZero()||!r.FirstObservedAt.Before(d.Floor)||r.LastObservedAt.Before(d.Floor)||d.RetainedRecords<1||d.ExpiredRecords<1||d.RetainedRecords>r.RecordCount||d.ExpiredRecords!=r.RecordCount-d.RetainedRecords||!validRetirementKey(d.OrdinalSHA256){return ErrCustodyCorrupt}
 return nil
}
func parseMixedDisposition(raw []byte,r ReadyReceipt)(MixedDisposition,error){
 var d MixedDisposition
 if e:=json.Unmarshal(raw,&d);e!=nil{return d,e}
 canonical,e:=json.Marshal(d);if e!=nil{return d,e}
 if !bytes.Equal(raw,canonical){return d,ErrCustodyCorrupt}
 return d,d.validate(r)
}
func PublishMixedProof(root,key string,r ReadyReceipt,d MixedDisposition)error{
 if e:=CheckVerificationRoot(root);e!=nil{return e}
 expected,e:=ReadyKey(r.SensorID,r.Stream,r.BatchID);if e!=nil||expected!=key{return ErrInvalidBatch}
 if e=d.validate(r);e!=nil{return e}
 raw,e:=json.Marshal(d);if e!=nil{return e}
 path:=filepath.Join(root,key+MixedSuffix)
 created,e:=readyLink(root,path,raw);if e!=nil{return e}
 if !created{actual,e:=readReadyFile(path,4096);if e!=nil{return e};if !bytes.Equal(actual,raw){return ErrCustodyCorrupt}}
 return syncDirectory(root)
}
func ReadMixedDisposition(directory,key string,r ReadyReceipt)(MixedDisposition,bool,error){
 expected,e:=ReadyKey(r.SensorID,r.Stream,r.BatchID);if e!=nil||expected!=key{return MixedDisposition{},false,ErrInvalidBatch}
 raw,e:=readReadyFile(filepath.Join(directory,RetiredDirectory,key+MixedSuffix),4096)
 if errors.Is(e,os.ErrNotExist){return MixedDisposition{},false,nil};if e!=nil{return MixedDisposition{},false,e}
 d,e:=parseMixedDisposition(raw,r);return d,e==nil,e
}
func(s *ReadyCustody)persistMixedDisposition(key string,r ReadyReceipt,raw []byte)error{
 if _,e:=parseMixedDisposition(raw,r);e!=nil{return e}
 root:=filepath.Join(s.directory,RetiredDirectory)
 path:=filepath.Join(root,key+MixedSuffix)
 created,e:=readyLink(root,path,raw);if e!=nil{return e}
 if !created{actual,e:=readReadyFile(path,4096);if e!=nil{return e};if !bytes.Equal(actual,raw){return ErrCustodyCorrupt}}
 return syncDirectory(root)
}

func MixedProofPublished(root,key string,r ReadyReceipt,d MixedDisposition)(bool,error){
 if e:=d.validate(r);e!=nil{return false,e}
 raw,e:=readReadyFile(filepath.Join(root,key+MixedSuffix),4096)
 if errors.Is(e,os.ErrNotExist){return false,nil};if e!=nil{return false,e}
 got,e:=parseMixedDisposition(raw,r);if e!=nil{return false,e}
 if got!=d{return false,ErrCustodyCorrupt}
 return true,nil
}
