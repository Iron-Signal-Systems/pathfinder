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
