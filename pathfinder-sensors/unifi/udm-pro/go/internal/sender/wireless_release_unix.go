//go:build linux || freebsd || darwin

package sender

import (
 "errors"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
)

func validateWirelessReleaseLine(stream,sensor string,line []byte)error{
 switch stream{
 case "wifi":_,e:=w.Decode[w.WiFiFacts](line,sensor);return e
 case "bluetooth_classic":_,e:=w.Decode[w.ClassicFacts](line,sensor);return e
 case "bluetooth_le":_,e:=w.Decode[w.LEFacts](line,sensor);return e
 default:return errors.New("sender: unknown wireless stream")
 }
}

// WirelessReleaseCandidate uses the existing durable per-lane spool.
// Deliberately exposes no pool handoff, active writer or delivery method.
// The caller supplies the isolated candidate root and stable original ID.
// Successful Publish transfers custody of exactly the supplied source bytes.
// No implicit device identity or report-count inference is performed.
type WirelessReleaseCandidate struct{spool *ReleaseSpool}
func OpenWirelessReleaseCandidate(root,sensor,stream string,limit int64,budget *VolumeBudget)(*WirelessReleaseCandidate,error){
 if !bulk.IsWirelessStream(stream){return nil,errors.New("sender: wireless stream required")}
 s,e:=openReleaseSpool(root,sensor,stream,"1",limit,budget);if e!=nil{return nil,e}
 return &WirelessReleaseCandidate{spool:s},nil
}
func(c *WirelessReleaseCandidate)Publish(id string,raw []byte)(Release,error){
 if c==nil||c.spool==nil{return Release{},ErrConflict}
 return c.spool.Publish(id,raw)
}
func(c *WirelessReleaseCandidate)ReadOriginal(id string)(Release,[]byte,error){
 if c==nil||c.spool==nil||!identity.MatchString(id){return Release{},nil,ErrConflict}
 s:=c.spool
 return s.load(batchKey(Descriptor{SensorID:s.sensor,Stream:s.stream,BatchID:id}))
}
