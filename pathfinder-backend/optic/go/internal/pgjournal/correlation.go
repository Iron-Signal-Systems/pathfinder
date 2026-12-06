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
