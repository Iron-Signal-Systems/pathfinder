//go:build linux || freebsd || darwin

package sender

import (
 "context"
 "errors"
)

// WirelessContainerCandidate stages independently released wireless
// originals into the EXISTING durable container pool implementation.
// No delivery, ACK settlement, compaction or producer-origin advancement
// is exposed. Callers must use an isolated root; normal pool open rejects
// pending wireless containers. One pool can retain all three lanes.
type WirelessContainerCandidate struct{pool *ContainerPool}
func OpenWirelessContainerCandidate(root,sensor string,limit,wireLimit int64,budget *VolumeBudget)(*WirelessContainerCandidate,error){
 p,e:=openContainerPoolProfile(root,limit,wireLimit,budget,sensor,CandidateObservationVersion,false,true)
 if e!=nil{return nil,e}
 return &WirelessContainerCandidate{pool:p},nil
}
func(c *WirelessContainerCandidate)Close()error{if c==nil||c.pool==nil{return nil};return c.pool.Close()}
func(c *WirelessContainerCandidate)Pending()([]DurableContainer,error){
 if c==nil||c.pool==nil{return nil,ErrConflict};return c.pool.PendingContainers()
}
// Handoff uses the standard streaming compression and in-place container
// finalization. Release deletion requires independently proven existing
// membership or successful durable pool publication, never a network ACK.
func(c *WirelessContainerCandidate)Handoff(ctx context.Context,lane *WirelessReleaseCandidate,max int)(int,error){
 if c==nil||c.pool==nil||lane==nil||lane.spool==nil||ctx==nil||max<1{return 0,ErrConflict}
 p,s:=c.pool,lane.spool
 if s.sensor!=p.sensor||overlaps(s.root,p.root)||!sameBudget(s.budget,p.budget){return 0,errors.New("sender: incompatible candidate lane/pool authority")}
 return s.HandoffContainer(ctx,p.root,p.wireLimit,max,p)
}
