//go:build freebsd || linux

package source

import (
 "context"
 "errors"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/correlation/go/projection"
 "github.com/jackc/pgx/v5"
)

// ProjectOriginal is the single-original execution boundary. No database
// transaction is open while reading COLD. A failed or pending read cannot
// publish a partial projection. The scheduler owns retry state.
func(r *Reader)ProjectOriginal(ctx context.Context,db *pgx.Conn,id int64,pin []byte,maxKeys int)(complete,changed bool,err error){
 return r.ProjectOriginalWithStageAnalysis(ctx,db,id,pin,maxKeys,true)
}

func(r *Reader)ProjectOriginalWithStageAnalysis(ctx context.Context,db *pgx.Conn,id int64,pin []byte,maxKeys int,analyzeStage bool)(complete,changed bool,err error){
 if r==nil||r.custody==nil||db==nil{return false,false,errors.New("invalid projection input")}
 p,e:=parseCandidate(id,pin);if e!=nil{return false,false,e}
 a,e:=projection.New(ctx,p.SensorID,p.Stream,p.SchemaVersion,p.Records,maxKeys)
 if e!=nil{return false,false,e}
 ok,e:=r.custody.Read(ctx,p,a)
 if e!=nil||!ok{return false,false,e}
 result,e:=a.Finish()
 if e!=nil{return false,false,e}
 changed,e=projection.MergeWithStageAnalysis(ctx,db,id,pin,result,analyzeStage)
 if e!=nil{return false,false,e}
 return true,changed,nil
}
