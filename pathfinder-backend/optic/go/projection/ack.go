package projection

import (
 "bytes"
 "crypto/ed25519"
 "encoding/json"
 "errors"
)

const AckProfile="pathfinder-optic-accepted-window-ack-v1"
const MaxAckBytes=4096

// Acknowledgment authenticates only a durably accepted window. A separate
// OPTIC-owned signing key is pinned by the publisher; no publisher key is
// reused as acknowledgment authority.
type Acknowledgment struct{
 Version int
 Profile,Authority,Scope,Epoch string
 Sequence int64
 MessageSHA256,BatchID string
 FirstOrdinal int64
 RecordCount int
}
func validAck(a Acknowledgment)bool{
 return a.Version==1&&a.Profile==AckProfile&&identifier.MatchString(a.Authority)&&identifier.MatchString(a.Scope)&&uuid.MatchString(a.Epoch)&&a.Sequence>0&&hex256.MatchString(a.MessageSHA256)&&a.MessageSHA256!=zeroDigest&&uuid.MatchString(a.BatchID)&&a.FirstOrdinal>0&&a.RecordCount>=1&&a.RecordCount<=MaxRecords
}
func AckFor(v Verified)(Acknowledgment,error){
 raw,e:=json.Marshal(v.Window)
 if e!=nil||validate(v.Window)!=nil||digest(raw)!=v.SHA256{return Acknowledgment{},errors.New("invalid verified projection")}
 w:=v.Window
 return Acknowledgment{1,AckProfile,w.Authority,w.Scope,w.Epoch,w.Sequence,v.SHA256,w.BatchID,w.FirstOrdinal,len(w.Records)},nil
}
func SignAck(a Acknowledgment,key ed25519.PrivateKey)([]byte,error){
 if !validAck(a)||len(key)!=ed25519.PrivateKeySize{return nil,errors.New("invalid acknowledgment signing input")}
 raw,e:=json.Marshal(a);if e!=nil{return nil,e}
 return json.Marshal(envelope{raw,ed25519.Sign(key,raw)})
}
func VerifyAck(data []byte,key ed25519.PublicKey,w Verified)error{
 if len(data)<1||len(data)>MaxAckBytes||len(key)!=ed25519.PublicKeySize{return errors.New("invalid acknowledgment bounds")}
 var env envelope;var a Acknowledgment
 if e:=json.Unmarshal(data,&env);e!=nil{return e}
 canonical,e:=json.Marshal(env)
 if e!=nil||!bytes.Equal(canonical,data)||!ed25519.Verify(key,env.Message,env.Signature){return errors.New("invalid acknowledgment signature")}
 if e=json.Unmarshal(env.Message,&a);e!=nil{return e}
 canonical,e=json.Marshal(a)
 if e!=nil||!bytes.Equal(canonical,env.Message)||!validAck(a){return errors.New("invalid acknowledgment message")}
 expected,e:=AckFor(w)
 if e!=nil||a!=expected{return errors.New("acknowledgment does not identify exact pending window")}
 return nil
}
