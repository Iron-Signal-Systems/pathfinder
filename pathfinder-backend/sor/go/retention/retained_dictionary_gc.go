package retention

import(
 "context"
 "errors"
 "fmt"

 "github.com/jackc/pgx/v5"
)
type retainedDictionary struct{fact,reference string}
var retainedDictionaries=map[string]retainedDictionary{
 "observations":{"observation_fact","observation_summary"},
 "wifi":{"sensor_wifi_fact","sensor_wifi_window"},
 "bluetooth_classic":{"sensor_bt_classic_fact","sensor_bt_classic_window"},
 "bluetooth_le":{"sensor_ble_fact","sensor_ble_window"},
}
type RetainedDictionaryGCResult struct{
 Examined,Removed int64
 SweepComplete bool
}
// ReclaimRetainedDictionary examines at most limit dictionary keys in
// a persistent keyset sweep. No OFFSET, no per-record counters, no
// complete-history aggregate or scan. An exact indexed existence probe
// checks each candidate against retained summaries in all tiers.
// The existing C shared/exclusive fence serializes creation/reuse,
// partition DDL and cleanup. FK RESTRICT remains final protection.
func ReclaimRetainedDictionary(ctx context.Context,conn *pgx.Conn,family string,limit int)(RetainedDictionaryGCResult,error){
 var zero RetainedDictionaryGCResult
 spec,ok:=retainedDictionaries[family]
 if ctx==nil||conn==nil||!ok||limit<1||limit>10000{return zero,errors.New("invalid retained dictionary GC request")}
 if _,ok:=ctx.Deadline();!ok{return zero,errors.New("bounded maintenance context required")}
 tx,e:=conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted});if e!=nil{return zero,e};defer tx.Rollback(context.Background())
 if e=retainedSettings(ctx,tx);e!=nil{return zero,e}
 // Prefer index probes rather than building a hash over retained
 // partitions. FK triggers retain their own integrity checks.
 if _,e=tx.Exec(ctx,"SET LOCAL enable_seqscan=off; SET LOCAL enable_hashjoin=off; SET LOCAL enable_mergejoin=off");e!=nil{return zero,e}
 var cursor []byte
 if e=tx.QueryRow(ctx,"SELECT last_key FROM pathfinder_c_retained.dictionary_gc_cursor WHERE family=$1 FOR UPDATE",family).Scan(&cursor);e!=nil{return zero,e}
 fact:=pgx.Identifier{retainedSchema,spec.fact}.Sanitize()
 refs:=pgx.Identifier{retainedSchema,spec.reference}.Sanitize()
 // Scalar correlated subquery with LIMIT 1 keeps the reference check
 // local to the selected dictionary key and stops on the first match.
 q:=fmt.Sprintf(`WITH keys AS MATERIALIZED (
 SELECT fact_key FROM %s WHERE fact_key>$1 ORDER BY fact_key LIMIT $2
 ), orphan AS MATERIALIZED (
 SELECT k.fact_key FROM keys k WHERE (SELECT true FROM %s r WHERE r.fact_key=k.fact_key LIMIT 1) IS NULL
 ), removed AS (
 DELETE FROM %s f USING orphan o WHERE f.fact_key=o.fact_key RETURNING f.fact_key
 )
 SELECT (SELECT count(*) FROM keys),(SELECT count(*) FROM removed),
 coalesce((SELECT fact_key FROM keys ORDER BY fact_key DESC LIMIT 1),''::bytea)`,fact,refs,fact)
 var result RetainedDictionaryGCResult;var last []byte
 if e=tx.QueryRow(ctx,q,cursor,limit).Scan(&result.Examined,&result.Removed,&last);e!=nil{return zero,e}
 if result.Examined<0||result.Examined>int64(limit)||result.Removed<0||result.Removed>result.Examined{return zero,errors.New("dictionary GC count mismatch")}
 result.SweepComplete=result.Examined<int64(limit)
 if result.SweepComplete{last=[]byte{}}
 if _,e=tx.Exec(ctx,"UPDATE pathfinder_c_retained.dictionary_gc_cursor SET last_key=$2,completed_sweeps=completed_sweeps+CASE WHEN $3 THEN 1 ELSE 0 END WHERE family=$1",family,last,result.SweepComplete);e!=nil{return zero,e}
 if e=tx.Commit(ctx);e!=nil{return zero,e};return result,nil
}
