package resourcewire

import(
 "context"
 "crypto/ed25519"
 "errors"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/hostsample"
)

// PublishSample takes a fresh host measurement and publishes the authenticated
// reading. It is called by the host supervisor at its configured cadence;
// failed sampling never refreshes the timestamp or substitutes zero usage.
func PublishSample(ctx context.Context,s *hostsample.Sampler,dir,scope string,key ed25519.PrivateKey)error{
 if s==nil{return errors.New("missing FreeBSD host sampler")}
 reading,e:=s.Read(ctx,false);if e!=nil{return e}
 data,e:=Sign(scope,reading,key);if e!=nil{return e}
 if e=ctx.Err();e!=nil{return e}
 return Publish(dir,data)
}
