package sensoringest

import (
 "context"
 "io"
 "bytes"
 "errors"
 "os"
 "path/filepath"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
)

// preserveWirelessCandidate is an isolated development seam, not a live
// receiver method. It reuses the existing immutable payload/receipt links
// and two directory barriers. It must only be called in disposable tests
// until whole-original A/B, roles and retention dispatch are integrated.
// No new endpoint, proof publication or retirement authority.
func(s *ReadyCustody) preserveWirelessCandidate(ctx context.Context,d bulk.Descriptor,encoded io.Reader)(CustodyReceipt,error){
 if s==nil||ctx==nil||(s.retirement&&!s.wirelessCandidate)||!bulk.IsWirelessStream(d.Stream){return CustodyReceipt{},ErrUnsupported}
 s.retireMu.RLock();defer s.retireMu.RUnlock()
 p,e:=s.prepareReadyStreamProfile(ctx,d,encoded,true);if e!=nil{return CustodyReceipt{},e}
 got,e:=s.publishReadyGroup([]pendingReady{p});if e!=nil{return CustodyReceipt{},e}
 return got[0],nil
}

const wirelessCandidateMarker=".wireless-isolated-custody-v1"
var wirelessCandidateBinding=[]byte("pathfinder-isolated-wireless-custody-v1\n")

// OpenWirelessCandidateCustody is an explicit isolated wireless-only
// profile. First open requires an empty trusted directory; normal
// receiver constructors refuse its persistent binding. Existing B-only
// proof root ownership requirements apply. Never call on deployed roots.
func OpenWirelessCandidateCustody(root string)(*ReadyCustody,error){
 if e:=CheckVerificationRoot(root);e!=nil{return nil,e}
 marker:=filepath.Join(root,wirelessCandidateMarker)
 data,e:=readReadyFile(marker,128)
 if errors.Is(e,os.ErrNotExist){
  entries,x:=os.ReadDir(root);if x!=nil{return nil,x}
  if len(entries)!=0{return nil,ErrUnsupported}
  if _,e=readyLink(root,marker,wirelessCandidateBinding);e!=nil{return nil,e}
  if e=syncDirectory(root);e!=nil{return nil,e}
  data,e=readReadyFile(marker,128)
 }
 if e!=nil{return nil,e};if !bytes.Equal(data,wirelessCandidateBinding){return nil,ErrCustodyCorrupt}
 s:=&ReadyCustody{directory:root,allowV6:true,allowV7:true,wirelessCandidate:true}
 if e=s.enableRetirement();e!=nil{return nil,e}
 return s,nil
}
func(s *ReadyCustody) PreserveWirelessCandidate(ctx context.Context,d bulk.Descriptor,encoded io.Reader)(CustodyReceipt,error){
 if s==nil||!s.wirelessCandidate{return CustodyReceipt{},ErrUnsupported}
 return s.preserveWirelessCandidate(ctx,d,encoded)
}
// Same exact .verified format and durability barriers. Only the isolated
// receiver profile consumes this proof. The caller is the independently
// authorized B process, not the sender or receiver.
func PublishWirelessCandidateVerificationProof(root,key string,r ReadyReceipt)error{
 if !bulk.IsWirelessStream(string(r.Stream))||r.SchemaVersion!="1"||!r.HasObservedRange(){return ErrUnsupported}
 if e:=CheckVerificationRoot(root);e!=nil{return e}
 return publishExactVerificationProof(root,key,r)
}

// CheckWirelessCandidateRoot is a read-only authority check for the
// isolated maintenance and B callers. It never opens receiver ownership.
func CheckWirelessCandidateRoot(root string)error{
 if e:=CheckVerificationRoot(root);e!=nil{return e}
 data,e:=readReadyFile(filepath.Join(root,wirelessCandidateMarker),128);if e!=nil{return e}
 if !bytes.Equal(data,wirelessCandidateBinding){return ErrCustodyCorrupt};return nil
}
