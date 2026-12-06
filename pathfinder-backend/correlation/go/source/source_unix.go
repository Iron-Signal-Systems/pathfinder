//go:build freebsd || linux

// Package source adapts the durable catalog candidate to exact cold readback.
// The correlation service must use provisional, batch-local output.
package source

import (
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "io"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/archive/go/custody"
)

type Reader struct{ custody *custody.CorrelationReader }

func Open(archiveRoot,readyRoot,zstd string)(*Reader,error){
 r,e:=custody.OpenCorrelationReader(archiveRoot,readyRoot,zstd)
 if e!=nil{return nil,e}
 return &Reader{custody:r},nil
}

// Read accepts the exact staged JSONB source pin. A pending original
// returns false,nil. An error never authorizes contribution publication.
// The caller owns disposal of all provisional output on error.
func(r *Reader)Read(ctx context.Context,discoveryID int64,pin []byte,dst io.Writer)(bool,error){
 if r==nil||r.custody==nil{return false,errors.New("invalid correlation reader")}
 p,e:=parseCandidate(discoveryID,pin);if e!=nil{return false,e}
 return r.custody.Read(ctx,p,dst)
}

func parseCandidate(discoveryID int64,pin []byte)(custody.CorrelationCandidate,error){
 var p custody.CorrelationCandidate
 if discoveryID<1||len(pin)==0||len(pin)>8192{return p,errors.New("invalid correlation candidate")}
 d:=json.NewDecoder(bytes.NewReader(pin))
 d.DisallowUnknownFields()
 if e:=d.Decode(&p);e!=nil{return p,e}
 var extra any
 if e:=d.Decode(&extra);e!=io.EOF||p.DiscoveryID!=discoveryID{return p,errors.New("candidate identity conflict")}
 return p,nil
}
