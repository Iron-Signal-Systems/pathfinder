package pgjournal

import (
 "context"
 "database/sql"
 "errors"
)
type AssessmentJournal struct{DB *sql.DB}
func(j AssessmentJournal)Step(ctx context.Context,b ProjectionBinding,limit int)(int64,bool,error){
 if j.DB==nil||limit<1||limit>4096{return 0,false,errors.New("invalid assessment bounds")}
 var n int64
 e:=j.DB.QueryRowContext(ctx,"SELECT assessed FROM optic_runtime.assess_next_evidence($1,$2,$3::uuid,$4)",b.Authority,b.Scope,b.Epoch,limit).Scan(&n)
 if errors.Is(e,sql.ErrNoRows){return 0,false,nil}
 if e!=nil{return 0,false,e}
 if n<1||n>int64(limit){return 0,false,errors.New("invalid assessment receipt")}
 return n,true,nil
}

type FindingResult struct{Assigned,Findings,NewObservations int64}
func(j AssessmentJournal)Aggregate(ctx context.Context,b ProjectionBinding,limit,hours int)(FindingResult,bool,error){
 var r FindingResult
 if j.DB==nil||limit<1||limit>4096||hours<1||hours>8760{return r,false,errors.New("invalid finding bounds")}
 e:=j.DB.QueryRowContext(ctx,"SELECT assigned,findings,new_observations FROM optic_runtime.aggregate_next_findings($1,$2,$3::uuid,$4,$5)",b.Authority,b.Scope,b.Epoch,limit,hours).Scan(&r.Assigned,&r.Findings,&r.NewObservations)
 if errors.Is(e,sql.ErrNoRows){return r,false,nil}
 if e!=nil{return r,false,e}
 if r.Assigned<1||r.Assigned>int64(limit)||r.Findings<1||r.Findings>r.Assigned||r.NewObservations<0||r.NewObservations>r.Assigned{return r,false,errors.New("invalid finding receipt")}
 return r,true,nil
}
