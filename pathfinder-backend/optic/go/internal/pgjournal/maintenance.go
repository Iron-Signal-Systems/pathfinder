package pgjournal
import("context";"database/sql";"errors")
type MaintenanceJournal struct{DB *sql.DB}
type StageReclamation struct{JobID,Ordinal,Bytes int64}
type ProjectionExpiration struct{Sequence int64;Records int;ReclaimedMatches int64}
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
 e:=j.DB.QueryRowContext(ctx,"SELECT sequence,expired_records,reclaimed_matches FROM optic_runtime.expire_projection_window($1,$2,$3::uuid,$4)",b.Authority,b.Scope,b.Epoch,days).Scan(&r.Sequence,&r.Records,&r.ReclaimedMatches)
 if errors.Is(e,sql.ErrNoRows){return r,false,nil};if e!=nil{return r,false,e}
 if r.Sequence<1||r.Records<0||r.Records>4096||r.ReclaimedMatches<0||r.ReclaimedMatches>4096||(r.Records==0&&r.ReclaimedMatches==0){return r,false,errors.New("invalid projection expiration receipt")};return r,true,nil
}

type FindingExpiration struct{FindingID,EvidenceRemoved,DecisionsRemoved int64;Finished bool}
func(j MaintenanceJournal)ExpireFinding(ctx context.Context,b ProjectionBinding,days,limit int)(FindingExpiration,bool,error){
 var r FindingExpiration
 if j.DB==nil||days<1||days>36500||limit<1||limit>4096{return r,false,errors.New("invalid finding retention")}
 e:=j.DB.QueryRowContext(ctx,"SELECT finding_id,evidence_removed,decisions_removed,finished FROM optic_runtime.expire_finding($1,$2,$3::uuid,$4,$5)",b.Authority,b.Scope,b.Epoch,days,limit).Scan(&r.FindingID,&r.EvidenceRemoved,&r.DecisionsRemoved,&r.Finished)
 if errors.Is(e,sql.ErrNoRows){return r,false,nil};if e!=nil{return r,false,e}
 if r.FindingID<1||r.EvidenceRemoved<0||r.EvidenceRemoved>int64(limit)||r.DecisionsRemoved<0||r.DecisionsRemoved>int64(limit)||(!r.Finished&&r.EvidenceRemoved==0&&r.DecisionsRemoved==0){return r,false,errors.New("invalid finding expiration receipt")};return r,true,nil
}

type SourceReclamation struct{JobID,Records,Deliveries int64}
func(j MaintenanceJournal)ReclaimSourceHistory(ctx context.Context,days,limit int)(SourceReclamation,bool,error){
 var r SourceReclamation
 if j.DB==nil||days<1||days>36500||limit<1||limit>4096{return r,false,errors.New("invalid source history retention")}
 e:=j.DB.QueryRowContext(ctx,"SELECT job_id,removed_records,removed_deliveries FROM optic_runtime.reclaim_source_history($1,$2)",days,limit).Scan(&r.JobID,&r.Records,&r.Deliveries)
 if errors.Is(e,sql.ErrNoRows){return r,false,nil};if e!=nil{return r,false,e}
 if r.JobID<1||r.Records<1||r.Records>int64(limit)||r.Deliveries<0{return r,false,errors.New("invalid source history reclamation receipt")};return r,true,nil
}

type HistoricalCompaction struct{RunID,WorkLinks int64}
func(j MaintenanceJournal)CompactHistoricalWork(ctx context.Context,b ProjectionBinding,days int)(HistoricalCompaction,bool,error){
 var r HistoricalCompaction
 if j.DB==nil||days<1||days>36500{return r,false,errors.New("invalid historical work retention")}
 e:=j.DB.QueryRowContext(ctx,"SELECT run_id,removed_work_links FROM optic_runtime.compact_historical_work($1,$2,$3::uuid,$4)",b.Authority,b.Scope,b.Epoch,days).Scan(&r.RunID,&r.WorkLinks)
 if errors.Is(e,sql.ErrNoRows){return r,false,nil};if e!=nil{return r,false,e}
 if r.RunID<1||r.WorkLinks<1||r.WorkLinks>4096{return r,false,errors.New("invalid historical work compaction receipt")};return r,true,nil
}

type AssertionExpiration struct{CollectionID,Versions,SemanticBytes int64}
func(j MaintenanceJournal)ExpireObsoleteAssertions(ctx context.Context,days,limit int)(AssertionExpiration,bool,error){
 var r AssertionExpiration
 if j.DB==nil||days<1||days>36500||limit<1||limit>4096{return r,false,errors.New("invalid assertion retention")}
 e:=j.DB.QueryRowContext(ctx,"SELECT collection_id,expired_versions,reclaimed_semantic_bytes FROM optic_runtime.expire_obsolete_assertions($1,$2)",days,limit).Scan(&r.CollectionID,&r.Versions,&r.SemanticBytes)
 if errors.Is(e,sql.ErrNoRows){return r,false,nil};if e!=nil{return r,false,e}
 if r.CollectionID<1||r.Versions<1||r.Versions>int64(limit)||r.SemanticBytes<1{return r,false,errors.New("invalid assertion expiration receipt")};return r,true,nil
}

type ObservableReclamation struct{Family string;Examined,Reclaimed int64}
func(j MaintenanceJournal)ReclaimObservableDictionary(ctx context.Context,limit int)(ObservableReclamation,bool,error){
 var r ObservableReclamation
 if j.DB==nil||limit<1||limit>4096{return r,false,errors.New("invalid observable reclamation limit")}
 e:=j.DB.QueryRowContext(ctx,"SELECT family,examined,reclaimed FROM optic_runtime.reclaim_observable_dictionary($1)",limit).Scan(&r.Family,&r.Examined,&r.Reclaimed)
 if errors.Is(e,sql.ErrNoRows){return r,false,nil};if e!=nil{return r,false,e}
 switch r.Family{case "ENDPOINT","IP_ADDRESS","NETWORK_RANGE","DOMAIN","URL","FILE_HASH","CERTIFICATE","CVE","ASN","EMAIL":default:return r,false,errors.New("invalid observable reclamation family")}
 if r.Examined<1||r.Examined>int64(limit)||r.Reclaimed<0||r.Reclaimed>r.Examined{return r,false,errors.New("invalid observable reclamation receipt")};return r,true,nil
}
