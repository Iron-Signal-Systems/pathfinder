package pgjournal
import("context";"database/sql";"errors")
type MaintenanceJournal struct{DB *sql.DB}
type StageReclamation struct{JobID,Ordinal,Bytes int64}
type ProjectionExpiration struct{Sequence int64;Records int}
func(j MaintenanceJournal)ReclaimStage(ctx context.Context,days int)(StageReclamation,bool,error){
 var r StageReclamation
 if j.DB==nil||days<1||days>36500{return r,false,errors.New("invalid stage retention")}
 e:=j.DB.QueryRowContext(ctx,"SELECT job_id,batch_ordinal,reclaimed_bytes FROM optic_runtime.reclaim_accepted_stage($1)",days).Scan(&r.JobID,&r.Ordinal,&r.Bytes)
 if errors.Is(e,sql.ErrNoRows){return r,false,nil};if e!=nil{return r,false,e}
 if r.JobID<1||r.Ordinal<0||r.Bytes<1||r.Bytes>64<<20{return r,false,errors.New("invalid stage reclamation receipt")};return r,true,nil
}
func(j MaintenanceJournal)Expire(ctx context.Context,b ProjectionBinding,days int)(ProjectionExpiration,bool,error){
 var r ProjectionExpiration
 if j.DB==nil||days<1||days>36500{return r,false,errors.New("invalid observation retention")}
 e:=j.DB.QueryRowContext(ctx,"SELECT sequence,expired_records FROM optic_runtime.expire_projection_window($1,$2,$3::uuid,$4)",b.Authority,b.Scope,b.Epoch,days).Scan(&r.Sequence,&r.Records)
 if errors.Is(e,sql.ErrNoRows){return r,false,nil};if e!=nil{return r,false,e}
 if r.Sequence<1||r.Records<1||r.Records>4096{return r,false,errors.New("invalid projection expiration receipt")};return r,true,nil
}
