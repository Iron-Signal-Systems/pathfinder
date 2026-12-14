package pgjournal
import(
 "context"
 "database/sql"
 "errors"
)
type NetworkCorrelationJournal struct{DB *sql.DB}
type IncrementalResult struct{Sequence int64;Examined int;Matched,Inserted int64}
func(j NetworkCorrelationJournal)Incremental(ctx context.Context,b ProjectionBinding,records,matches int)(IncrementalResult,bool,error){
 var r IncrementalResult
 if j.DB==nil||records<1||records>4096||matches<1||matches>1000000{return r,false,errors.New("invalid incremental correlation limits")}
 e:=j.DB.QueryRowContext(ctx,"SELECT sequence,examined,matched,inserted FROM optic_runtime.correlate_incremental_network($1,$2,$3::uuid,$4,$5)",b.Authority,b.Scope,b.Epoch,records,matches).Scan(&r.Sequence,&r.Examined,&r.Matched,&r.Inserted)
 if errors.Is(e,sql.ErrNoRows){return r,false,nil}
 if e!=nil{return r,false,e}
 if r.Sequence<1||r.Examined<1||r.Examined>records||r.Matched<0||r.Matched>int64(matches)||r.Inserted<0||r.Inserted>r.Matched{return r,false,errors.New("invalid incremental receipt")}
 return r,true,nil
}

type HistoricalResult struct{RunID,Sequence int64;Examined,Eligible,Expired int;Matched,Inserted int64;Finished bool}
func(j NetworkCorrelationJournal)Historical(ctx context.Context,b ProjectionBinding,records,matches,work,days int)(HistoricalResult,bool,error){
 var r HistoricalResult
 if j.DB==nil||records<1||records>4096||matches<1||matches>1000000||work<1||work>4096||days<0||days>36500{return r,false,errors.New("invalid historical correlation limits")}
 e:=j.DB.QueryRowContext(ctx,"SELECT run_id,sequence,examined,eligible,matched,inserted,finished,expired FROM optic_runtime.correlate_historical_network($1,$2,$3::uuid,$4,$5,$6,$7)",b.Authority,b.Scope,b.Epoch,records,matches,work,days).Scan(&r.RunID,&r.Sequence,&r.Examined,&r.Eligible,&r.Matched,&r.Inserted,&r.Finished,&r.Expired)
 if errors.Is(e,sql.ErrNoRows){return r,false,nil}
 if e!=nil{return r,false,e}
 if r.RunID<1||r.Sequence<1||r.Expired<0||r.Expired>4096||(r.Expired==0&&r.Examined<1)||(r.Expired>0&&(r.Examined!=0||r.Eligible!=0||r.Matched!=0||r.Inserted!=0))||r.Examined>records||r.Eligible<0||r.Eligible>r.Examined||r.Matched<0||r.Matched>int64(matches)||r.Inserted<0||r.Inserted>r.Matched{return r,false,errors.New("invalid historical receipt")}
 return r,true,nil
}
