package pgjournal

import (
 "context"
 "database/sql"
 "errors"
)

type LifecycleJournal struct{DB *sql.DB}
type LifecycleResult struct{JobID,MemberCount int64;State string}

// Step invokes one owner-controlled reconciliation transaction. No arbitrary
// job identifier, lifecycle mutation or source table access is granted.
func(j LifecycleJournal)Step(ctx context.Context,profiles []string,maxMembers int)(LifecycleResult,bool,error){
 var r LifecycleResult
 if j.DB==nil||len(profiles)<1||len(profiles)>128||maxMembers<1||maxMembers>1000000{return r,false,errors.New("invalid lifecycle bounds")}
 err:=j.DB.QueryRowContext(ctx,"SELECT job_id,member_count,state FROM optic_runtime.reconcile_next_snapshot($1::text[],$2)",profiles,maxMembers).Scan(&r.JobID,&r.MemberCount,&r.State)
 if errors.Is(err,sql.ErrNoRows){return r,false,nil}
 if err!=nil{return r,false,err}
 if r.JobID<1||r.MemberCount<0||(r.State!="SNAPSHOT_RECONCILED"&&r.State!="SNAPSHOT_BLOCKED"){return r,false,errors.New("invalid lifecycle receipt")}
 return r,true,nil
}
