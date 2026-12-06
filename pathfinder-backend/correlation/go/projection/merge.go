package projection

import (
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "time"

 "github.com/jackc/pgx/v5"
)

// Merge publishes only a completely verified, locally aggregated original.
// Caller must not call it after a failed or pending source read. One
// dedicated database connection per writer; no database work during decode.
func Merge(ctx context.Context,db *pgx.Conn,id int64,pin []byte,result Result)(bool,error){
 return MergeWithStageAnalysis(ctx,db,id,pin,result,true)
}

// MergeWithStageAnalysis retains identical publication and replay semantics.
// The analysis switch changes only the temporary table planner statistics.
func MergeWithStageAnalysis(ctx context.Context,db *pgx.Conn,id int64,pin []byte,result Result,analyzeStage bool)(bool,error){
 if ctx==nil||db==nil||id<1||!json.Valid(pin)||result.Records<1||result.Records>1000000||len(result.Rows)>1000000{return false,errors.New("invalid projection merge")}
 if result.Coverage!="supported"&&(result.Coverage!="unsupported_stream"||len(result.Rows)!=0){return false,errors.New("invalid projection coverage")}
 payload,e:=json.Marshal(result);if e!=nil{return false,e}
 digest:=sha256.Sum256(payload);hash:=hex.EncodeToString(digest[:])
 tx,e:=db.Begin(ctx);if e!=nil{return false,e}
 defer func(){c,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel();_ = tx.Rollback(c)}()
 if _,e=tx.Exec(ctx,"SET LOCAL synchronous_commit=on");e!=nil{return false,e}
 // Negative IDs are reserved for transaction-scoped original merge locks;
 // the scheduler session lock uses a positive key. No UPDATE privilege
 // on the immutable candidate table is needed to serialize exact replay.
 if _,e=tx.Exec(ctx,"SELECT pg_advisory_xact_lock(-$1::bigint)",id);e!=nil{return false,e}
 var same,pending bool
 var sensor,stream string
 var records int64
 var prior *string
 // One indexed identity lookup after acquiring the original lock. The
 // replay and pending state belong to this same transaction snapshot.
 if e=tx.QueryRow(ctx,`SELECT c.source_pin=$2::text::jsonb,c.source_pin->>'sensor_id',c.source_pin->>'stream',
 (c.source_pin->>'record_count')::bigint,p.result_sha256::text,q.discovery_id IS NOT NULL
 FROM correlation.original_candidate c
 LEFT JOIN correlation.projected_original p USING(discovery_id)
 LEFT JOIN correlation.pending_original q USING(discovery_id)
 WHERE c.discovery_id=$1`,id,string(pin)).Scan(&same,&sensor,&stream,&records,&prior,&pending);e!=nil{return false,e}
 if !same||records!=result.Records||(stream=="observations")!=(result.Coverage=="supported"){return false,errors.New("projection source or coverage conflict")}
 if prior!=nil{
  if *prior!=hash{return false,errors.New("conflicting projection replay")}
  return false,tx.Commit(ctx)
 }
 if !pending{return false,errors.New("missing pending original")}
 if _,e=tx.Exec(ctx,`INSERT INTO correlation.projected_original(discovery_id,projection_version,result_sha256,source_records,coverage,contribution_rows) VALUES($1,$2,$3,$4,$5,$6)`,id,Version,hash,result.Records,result.Coverage,len(result.Rows));e!=nil{return false,e}
 if len(result.Rows)>0{
  // Session-private stage belongs to this persistent worker connection.
  // Commit empties it; rollback restores the previous empty state, including
  // rolling back first creation if necessary. No durable staging or extra copy.
  if _,e=tx.Exec(ctx,`CREATE TEMP TABLE IF NOT EXISTS correlation_stage (
   sensor_id text NOT NULL,interface_name text NOT NULL,interface_index integer NOT NULL,vlan integer NOT NULL,
   kind text NOT NULL,name text COLLATE "C" NOT NULL,ip text NOT NULL,utc_hour bigint NOT NULL,
   observation_count bigint NOT NULL,first_ns bigint NOT NULL,last_ns bigint NOT NULL
  ) ON COMMIT DELETE ROWS`);e!=nil{return false,e}
  n,e:=tx.CopyFrom(ctx,pgx.Identifier{"pg_temp","correlation_stage"},[]string{"sensor_id","interface_name","interface_index","vlan","kind","name","ip","utc_hour","observation_count","first_ns","last_ns"},
   pgx.CopyFromSlice(len(result.Rows),func(i int)([]any,error){
    r:=result.Rows[i]
    if r.Sensor!=sensor||r.Count<1||r.Count>records{return nil,errors.New("invalid scoped contribution")}
    return []any{r.Sensor,r.Interface,int32(r.InterfaceIndex),int32(r.VLAN),r.Kind,r.Name,r.IP,r.Hour,r.Count,r.FirstNS,r.LastNS},nil
   }))
  if e!=nil{return false,e};if n!=int64(len(result.Rows)){return false,errors.New("incomplete COPY")}
  // Autovacuum cannot analyze another session's temporary table. Supply
  // actual cardinality before planning the large permanent-table join.
  if analyzeStage{if _,e=tx.Exec(ctx,"ANALYZE pg_temp.correlation_stage");e!=nil{return false,e}}
  if _,e=tx.Exec(ctx,`INSERT INTO correlation.relationship(sensor_id,interface_name,interface_index,vlan,kind,name,ip)
   SELECT DISTINCT sensor_id,interface_name,interface_index,vlan,kind,name,ip::inet FROM pg_temp.correlation_stage
   ORDER BY 1,2,3,4,5,6,7 ON CONFLICT(sensor_id,interface_name,interface_index,vlan,kind,name,ip) DO NOTHING`);e!=nil{return false,e}
  // Resolve only staged keys. The lateral boundary prevents the planner from
  // flattening this into a join that hashes or scans the growing relationship
  // table as a whole. The full unique key and deterministic write order stay
  // unchanged. The row-count gate rejects any unresolved contribution.
  tag,e:=tx.Exec(ctx,`INSERT INTO correlation.original_contribution(discovery_id,relationship_id,utc_hour,observation_count,first_ns,last_ns)
   SELECT $1,r.relationship_id,s.utc_hour,s.observation_count,s.first_ns,s.last_ns
   FROM pg_temp.correlation_stage s CROSS JOIN LATERAL (
    SELECT relationship_id FROM correlation.relationship r
    WHERE (r.sensor_id,r.interface_name,r.interface_index,r.vlan,r.kind,r.name,r.ip)=(s.sensor_id,s.interface_name,s.interface_index,s.vlan,s.kind,s.name,s.ip::inet)
    OFFSET 0
   ) r
   ORDER BY r.relationship_id,s.utc_hour`,id)
  if e!=nil{return false,e};if tag.RowsAffected()!=n{return false,errors.New("incomplete contribution merge")}
  if _,e=tx.Exec(ctx,`INSERT INTO correlation.hourly_activity AS h(relationship_id,utc_hour,observation_count,first_ns,last_ns)
   SELECT relationship_id,utc_hour,observation_count,first_ns,last_ns FROM correlation.original_contribution WHERE discovery_id=$1
   ORDER BY relationship_id,utc_hour
   ON CONFLICT(relationship_id,utc_hour) DO UPDATE SET observation_count=h.observation_count+excluded.observation_count,
   first_ns=least(h.first_ns,excluded.first_ns),last_ns=greatest(h.last_ns,excluded.last_ns)`,id);e!=nil{return false,e}
 }
 var removed bool
 if e=tx.QueryRow(ctx,"SELECT correlation.finish_pending($1)",id).Scan(&removed);e!=nil{return false,e};if !removed{return false,errors.New("pending removal conflict")}
 if e=tx.Commit(ctx);e!=nil{return false,fmt.Errorf("projection commit: %w",e)}
 return true,nil
}
