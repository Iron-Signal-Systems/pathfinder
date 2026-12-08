package sensoringest

import (
 "context"
 "io"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
)

// preserveWirelessCandidate is an isolated development seam, not a live
// receiver method. It reuses the existing immutable payload/receipt links
// and two directory barriers. It must only be called in disposable tests
// until whole-original A/B, roles and retention dispatch are integrated.
// No new endpoint, proof publication or retirement authority.
func(s *ReadyCustody) preserveWirelessCandidate(ctx context.Context,d bulk.Descriptor,encoded io.Reader)(CustodyReceipt,error){
 if s==nil||ctx==nil||s.retirement||!bulk.IsWirelessStream(d.Stream){return CustodyReceipt{},ErrUnsupported}
 s.retireMu.RLock();defer s.retireMu.RUnlock()
 p,e:=s.prepareReadyStreamProfile(ctx,d,encoded,true);if e!=nil{return CustodyReceipt{},e}
 got,e:=s.publishReadyGroup([]pendingReady{p});if e!=nil{return CustodyReceipt{},e}
 return got[0],nil
}
