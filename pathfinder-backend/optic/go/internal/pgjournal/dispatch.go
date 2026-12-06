package pgjournal

import (
 "context"
 "crypto/rand"
 "database/sql"
 "errors"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/dispatch"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/processing"
)
type DispatchJournal struct{DB *sql.DB}
var _ dispatch.Journal=DispatchJournal{}
func(j DispatchJournal)Claim(ctx context.Context,profiles []string,lease,retry time.Duration,max int)(dispatch.Work,bool,error){
 var w dispatch.Work
 if j.DB==nil||len(profiles)<1||len(profiles)>128||lease<61*time.Second||lease>3720*time.Second||retry<time.Minute||retry>24*time.Hour||max<1||max>16{return w,false,errors.New("invalid dispatch claim")}
 if _,e:=rand.Read(w.Token[:]);e!=nil{return w,false,e}
 var hash []byte
 e:=j.DB.QueryRowContext(ctx,"SELECT job_id,retrieval_id,collection_id,artifact_id,artifact_sha256,original_bytes,stored_bytes,parser_profile,sealed FROM optic_runtime.claim_processing($1,$2,$3,$4,$5)",w.Token[:],profiles,int(lease/time.Second),int(retry/time.Second),max).Scan(&w.Job.JobID,&w.Job.RetrievalID,&w.Job.CollectionID,&w.Job.ArtifactID,&hash,&w.Job.OriginalBytes,&w.StoredBytes,&w.Job.ParserProfile,&w.Sealed)
 if e==sql.ErrNoRows{return dispatch.Work{},false,nil};if e!=nil{return dispatch.Work{},false,e}
 if len(hash)!=32||w.Job.JobID<1||w.StoredBytes<1{return dispatch.Work{},false,errors.New("invalid durable dispatch identity")};copy(w.Job.ArtifactSHA256[:],hash)
 return w,true,nil
}
func(j DispatchJournal)Sink(w dispatch.Work)processing.Sink{return StageSink{DB:j.DB,Job:w.Job}}
func(j DispatchJournal)Accept(ctx context.Context,w dispatch.Work,records int,bytes int64)error{
 var ok bool
 e:=j.DB.QueryRowContext(ctx,"SELECT optic_runtime.accept_dispatched_job($1,$2,$3,$4)",w.Job.JobID,w.Token[:],records,bytes).Scan(&ok)
 if e!=nil{return e};if !ok{return errors.New("dispatch publication not proven")};return nil
}
func(j DispatchJournal)Finish(ctx context.Context,w dispatch.Work,state string)(string,error){
 var actual string
 e:=j.DB.QueryRowContext(ctx,"SELECT optic_runtime.finish_processing_dispatch($1,$2,$3)",w.Job.JobID,w.Token[:],state).Scan(&actual)
 if e!=nil{return "",e};if actual!="PROCESSING_ACCEPTED"&&actual!="PROCESSING_RETRY"{return "",errors.New("dispatch terminal not proven")};return actual,nil
}
