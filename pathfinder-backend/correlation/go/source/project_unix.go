//go:build freebsd || linux

package source

import (
 "context"
 "encoding/json"
 "errors"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/archive/go/custody"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/correlation/go/projection"
 "github.com/jackc/pgx/v5"
)

// ProjectOriginal is the single-original execution boundary. No database
// transaction is open while reading COLD. A failed or pending read cannot
// publish a partial projection. The scheduler owns retry state.
func(r *Reader)ProjectOriginal(ctx context.Context,db *pgx.Conn,id int64,pin []byte,maxKeys int)(complete,changed bool,err error){
 if r==nil||db==nil||len(pin)==0||len(pin)>8192{return false,false,errors.New("invalid projection input")}
 var p custody.CorrelationCandidate
 if e:=json.Unmarshal(pin,&p);e!=nil{return false,false,e}
 if p.DiscoveryID!=id{return false,false,errors.New("candidate identity conflict")}
 a,e:=projection.New(ctx,p.SensorID,p.Stream,p.SchemaVersion,p.Records,maxKeys)
 if e!=nil{return false,false,e}
 ok,e:=r.Read(ctx,id,pin,a)
 if e!=nil||!ok{return false,false,e}
 result,e:=a.Finish()
 if e!=nil{return false,false,e}
 changed,e=projection.Merge(ctx,db,id,pin,result)
 if e!=nil{return false,false,e}
 return true,changed,nil
}
