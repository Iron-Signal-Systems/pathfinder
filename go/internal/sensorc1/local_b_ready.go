package sensorc1

// Commit-ready relational B, modeled on FI's receiver-authenticated C1.
// This development path trusts an independently operator-pinned roster,
// not A's prepared rows. It is NOT the exhaustive field audit and must
// not be advertised as one or grant canonical acceptance.
import (
    "context"
    "errors"
    "fmt"
    "os"
    "path/filepath"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/go/internal/sensoringest"
    "github.com/Iron-Signal-Systems/pathfinder/go/internal/sensorsor"
    "github.com/jackc/pgx/v5"
)

type localReadyBatch struct {
    LocalFrozenBatch
    start int64
}
type localReadySegment struct {
    LocalFrozenSegment
    stream sensoringest.Stream
    id,path,version string
    pending map[string]localReadyBatch
}

func localReadySegments(root string,r LocalFrozenRoster)([]*localReadySegment,error){
    out:=make([]*localReadySegment,0,len(r.Segments))
    for _,s:=range r.Segments{
        path:=filepath.Join(root,s.RelativePath)
        stream,err:=frozenStream(root,path);if err!=nil{return nil,err}
        version:=map[sensoringest.Stream]string{sensoringest.Observations:"5",sensoringest.Conntrack:"1",sensoringest.Identity:"1",sensoringest.Health:"2"}[stream]
        if version==""{return nil,errors.New("C1 ready B: unsupported stream")}
        v:=&localReadySegment{LocalFrozenSegment:s,stream:stream,id:sensorsor.ID("frozen-import-segment-v1",r.SensorUUID,string(stream),s.SHA256),path:path,version:version,pending:map[string]localReadyBatch{}}
        ordinal:=int64(1)
        for _,b:=range s.Batches{v.pending[b.UUID]=localReadyBatch{LocalFrozenBatch:b,start:ordinal};ordinal+=int64(b.Records)}
        out=append(out,v)
    }
    return out,nil
}

// A NOTIFY is only a wakeup; the independent durable ledger is authority.
// Register LISTEN before the first scan; reconnect/restart can rediscover
// any committed group without relying on delivered notifications.
func RunLocalCommitReadyB(parent context.Context,root string,r LocalFrozenRoster,manifest,socket,role string,maxWait time.Duration,onProgress func(BVerificationProgress))(result LocalBResult,err error){
    if parent==nil||maxWait<=0{return result,errors.New("C1 ready B: invalid configuration")}
    began:=time.Now()
    summary,err:=validateLocalFrozenInventory(parent,root,r,manifest);if err!=nil{return result,err}
    segments,err:=localReadySegments(root,r);if err!=nil{return result,err}
    v,err:=OpenLocalPGVerifier(parent,socket,role);if err!=nil{return result,err}
    defer v.Close(context.Background())
    result.WorkersOpened=1;result.PeakWorkers=1
    if _,err=v.conn.Exec(parent,"LISTEN pathfinder_c1_commit_ready");err!=nil{return result,err}
    lastProgress:=time.Now()
    for result.VerifiedBatches<int64(r.Batches){
        if err=parent.Err();err!=nil{return result,err}
        // One set-based readiness query per wakeup, not one polling
        // transaction per assigned original. Only unverified IDs are sent.
        ids:=make([]string,0,r.Batches-int(result.VerifiedBatches))
        for _,s:=range segments{for id:=range s.pending{ids=append(ids,id)}}
        rows,e:=v.conn.Query(parent,"SELECT batch_id::text FROM pathfinder.sensor_batch_index_completion WHERE batch_id=ANY($1::text[]::uuid[])",ids)
        if e!=nil{return result,e}
        ready:=make(map[string]bool)
        for rows.Next(){var id string;if e=rows.Scan(&id);e!=nil{rows.Close();return result,e};ready[id]=true}
        e=rows.Err();rows.Close();if e!=nil{return result,e}
        for _,s:=range segments{
            group:=make([]localReadyBatch,0)
            records:=0
            for _,b:=range s.Batches{
                p,ok:=s.pending[b.UUID];if !ok||!ready[b.UUID]{continue}
                if records+p.Records>localBulkTargetRecords&&len(group)>0{
                    if e=v.verifyReadyGroup(parent,r.SensorUUID,s,group);e!=nil{return result,e}
                    for _,x:=range group{delete(s.pending,x.UUID);result.VerifiedBatches++;result.VerifiedRecords+=int64(x.Records);summary.ByStream[s.stream]+=int64(x.Records)}
                    lastProgress=time.Now()
                    if onProgress!=nil{onProgress(BVerificationProgress{Batches:result.VerifiedBatches,Records:result.VerifiedRecords,ExpectedRecords:r.Records,Elapsed:time.Since(began)})}
                    group=group[:0];records=0
                }
                group=append(group,p);records+=p.Records
            }
            if len(group)>0{
                if e=v.verifyReadyGroup(parent,r.SensorUUID,s,group);e!=nil{return result,e}
                for _,x:=range group{delete(s.pending,x.UUID);result.VerifiedBatches++;result.VerifiedRecords+=int64(x.Records);summary.ByStream[s.stream]+=int64(x.Records)}
                lastProgress=time.Now()
                if onProgress!=nil{onProgress(BVerificationProgress{Batches:result.VerifiedBatches,Records:result.VerifiedRecords,ExpectedRecords:r.Records,Elapsed:time.Since(began)})}
            }
        }
        if result.VerifiedBatches==int64(r.Batches){break}
        if time.Since(lastProgress)>maxWait{return result,errors.New("C1 ready B: no durable progress within deadline")}
        // Timeout handles a lost/coalesced notification, without spinning
        // on an uncommitted batch or holding a read transaction open.
        wait,cancel:=context.WithTimeout(parent,time.Second)
        _,e=v.conn.WaitForNotification(wait);cancel()
        if e!=nil&&!errors.Is(e,context.DeadlineExceeded){return result,e}
    }
    if result.VerifiedRecords!=r.Records{return result,errors.New("C1 ready B: source totals mismatch")}
    if err=v.VerifyFinalCatalog(parent);err!=nil{return result,err}
    if _,err=validateLocalFrozenInventory(parent,root,r,manifest);err!=nil{return result,err}
    summary.Files=r.Files;summary.Batches=r.Batches;summary.Records=r.Records
    result.Source=summary;result.Elapsed=time.Since(began)
    return result,nil
}

func(v *LocalPGVerifier)verifyReadyGroup(ctx context.Context,sensor string,s *localReadySegment,group []localReadyBatch)error{
    if len(group)==0{return errors.New("C1 ready B: empty group")}
    info,err:=os.Lstat(s.path);if err!=nil{return err}
    if !info.Mode().IsRegular()||info.Size()!=s.StoredBytes{return errors.New("C1 ready B: source metadata changed")}
    tx,err:=v.conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.RepeatableRead,AccessMode:pgx.ReadOnly});if err!=nil{return err}
    defer tx.Rollback(context.Background())
    ids,wires,hashes,refs:=make([]string,0,len(group)),make([]string,0,len(group)),make([]string,0,len(group)),make([]string,0,len(group))
    counts,sizes,starts:=make([]int64,0,len(group)),make([]int64,0,len(group)),make([]int64,0,len(group))
    for _,b:=range group{ids=append(ids,b.UUID);wires=append(wires,b.WireID);hashes=append(hashes,b.SHA256);refs=append(refs,fmt.Sprintf("frozen-replay:%s#%s",s.path,b.WireID));counts=append(counts,int64(b.Records));sizes=append(sizes,int64(b.Bytes));starts=append(starts,b.start)}
    var ok bool
    if err=tx.QueryRow(ctx,`SELECT count(*)=1 AND COALESCE(bool_and(segment_id=$1::text::uuid AND sensor_id=$2::text::uuid AND stream=$3 AND source_filename=$4 AND stored_sha256=$5 AND stored_bytes=$6 AND record_count=$7 AND custody_reference=$8),false) FROM pathfinder.sensor_segment WHERE segment_id=$1::text::uuid OR (sensor_id=$2::text::uuid AND stream=$3 AND stored_sha256=$5)`,s.id,sensor,string(s.stream),filepath.Base(s.path),s.SHA256,s.StoredBytes,s.Records,s.path).Scan(&ok);err!=nil{return err}
    if !ok{return errors.New("C1 ready B: segment custody mismatch")}
    if err=tx.QueryRow(ctx,`WITH e AS (SELECT * FROM unnest($1::text[],$2::text[],$3::text[],$4::text[],$5::bigint[],$6::bigint[]) AS x(id,wire,hash,ref,n,bytes))
        SELECT count(*)=cardinality($1::text[]) AND COALESCE(bool_and(
            b.batch_id=e.id::uuid AND b.sensor_id=$7::text::uuid AND b.stream=$8 AND b.wire_batch_id=e.wire
            AND b.schema_version=$9 AND b.payload_sha256=e.hash AND b.custody_reference=e.ref
            AND b.record_count=e.n AND b.payload_bytes=e.bytes AND b.segment_id=$10::text::uuid
            AND b.preserved_at=$11 AND c.indexed_record_count=e.n AND c.indexer_version='sensorsor-copy-v1'),false)
        FROM e JOIN pathfinder.sensor_batch b ON b.batch_id=e.id::uuid
        JOIN pathfinder.sensor_batch_index_completion c ON c.batch_id=b.batch_id`,
        ids,wires,hashes,refs,counts,sizes,sensor,string(s.stream),s.version,s.id,localPGTime(info.ModTime().UTC())).Scan(&ok);err!=nil{return err}
    if !ok{return errors.New("C1 ready B: original batch or completion metadata mismatch")}
    table,err:=readbackBase(string(s.stream));if err!=nil{return err}
    // Count exact original ordinals, not merely a total. Time partitioned
    // uniqueness alone does not prevent duplicate ordinals at other times.
    q:=`WITH e AS (SELECT * FROM unnest($1::text[],$2::bigint[],$3::bigint[]) AS x(id,n,start)),
        p AS (SELECT d.batch_id,count(*) AS n,count(DISTINCT d.record_ordinal) AS distinct_n,
            min(d.record_ordinal) AS lo,max(d.record_ordinal) AS hi,min(d.observed_at) AS first_seen,max(d.observed_at) AS last_seen,
            bool_and(d.sensor_id=$4::text::uuid AND d.stream=$5 AND d.segment_record_ordinal IS NOT NULL
                AND d.segment_record_ordinal=e.start+d.record_ordinal-1) AS valid
            FROM pathfinder.`+table+` d JOIN e ON d.batch_id=e.id::uuid GROUP BY d.batch_id)
        SELECT count(*)=cardinality($1::text[]) AND COALESCE(bool_and(p.n=e.n AND p.distinct_n=e.n AND p.lo=1 AND p.hi=e.n AND p.valid
            AND p.first_seen=b.first_observed_at AND p.last_seen=b.last_observed_at),false)
        FROM e JOIN p ON p.batch_id=e.id::uuid JOIN pathfinder.sensor_batch b ON b.batch_id=p.batch_id`
    if err=tx.QueryRow(ctx,q,ids,counts,starts,sensor,string(s.stream)).Scan(&ok);err!=nil{return err}
    if !ok{return errors.New("C1 ready B: parent ordinal or timestamp coverage mismatch")}
    if err=verifyReadyChildCoverage(ctx,tx,table,ids);err!=nil{return err}
    return tx.Commit(ctx)
}

func verifyReadyChildCoverage(ctx context.Context,tx pgx.Tx,table string,ids []string)error{
    // Verify child cardinality and contiguous child ordinals against the
    // committed raw evidence. This is relational coverage, not an
    // independent comparison of every child field to original custody.
    var queries []string
    switch table{
    case "sensor_observation":
        queries=append(queries,`WITH p AS MATERIALIZED (SELECT observed_at,observation_id,raw_record FROM pathfinder.sensor_observation WHERE batch_id=ANY($1::text[]::uuid[])),
            c AS (SELECT d.observation_at,d.observation_id,count(*) n,min(question_ordinal) lo,max(question_ordinal) hi FROM pathfinder.sensor_dns_question d JOIN p ON (d.observation_at,d.observation_id)=(p.observed_at,p.observation_id) GROUP BY 1,2)
            SELECT NOT EXISTS(SELECT 1 FROM p LEFT JOIN c ON (c.observation_at,c.observation_id)=(p.observed_at,p.observation_id)
            WHERE coalesce(c.n,0)<>jsonb_array_length(coalesce(nullif(p.raw_record#>'{observed,dns,questions}','null'::jsonb),'[]'::jsonb)) OR (c.n>0 AND (c.lo<>0 OR c.hi<>c.n-1)))`,
        `WITH p AS MATERIALIZED (SELECT observed_at,observation_id,raw_record FROM pathfinder.sensor_observation WHERE batch_id=ANY($1::text[]::uuid[])),
            c AS (SELECT d.observation_at,d.observation_id,d.section,count(*) n,min(record_ordinal) lo,max(record_ordinal) hi FROM pathfinder.sensor_dns_record d JOIN p ON (d.observation_at,d.observation_id)=(p.observed_at,p.observation_id) GROUP BY 1,2,3)
            SELECT NOT EXISTS(SELECT 1 FROM p CROSS JOIN (VALUES ('answer','answers'),('authority','authorities'),('additional','additionals')) AS s(section,key)
            LEFT JOIN c ON (c.observation_at,c.observation_id,c.section)=(p.observed_at,p.observation_id,s.section)
            WHERE coalesce(c.n,0)<>jsonb_array_length(coalesce(nullif(p.raw_record#>ARRAY['observed','dns',s.key],'null'::jsonb),'[]'::jsonb)) OR (c.n>0 AND (c.lo<>0 OR c.hi<>c.n-1)))`)
    case "sensor_identity_snapshot":
        queries=append(queries,`WITH p AS MATERIALIZED (SELECT snapshot_id,raw_record FROM pathfinder.sensor_identity_snapshot WHERE batch_id=ANY($1::text[]::uuid[])),
            c AS (SELECT d.snapshot_id,count(*) n,min(endpoint_ordinal) lo,max(endpoint_ordinal) hi FROM pathfinder.sensor_identity_endpoint d JOIN p USING(snapshot_id) GROUP BY 1)
            SELECT NOT EXISTS(SELECT 1 FROM p LEFT JOIN c USING(snapshot_id)
            WHERE coalesce(c.n,0)<>jsonb_array_length(coalesce(nullif(p.raw_record->'endpoints','null'::jsonb),'[]'::jsonb)) OR (c.n>0 AND (c.lo<>0 OR c.hi<>c.n-1)))`)
    }
    for _,q:=range queries{var ok bool;if err:=tx.QueryRow(ctx,q,ids).Scan(&ok);err!=nil{return err};if !ok{return errors.New("C1 ready B: child coverage mismatch")}}
    return nil
}
