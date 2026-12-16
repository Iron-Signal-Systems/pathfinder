// Finite development processing retained exclusively for regression coverage.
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
    "sort"
    "strings"
    "sync"
    "sync/atomic"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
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
    receiverDir,receiverSensorID string
    pending map[string]localReadyBatch
}

func localReadySegments(root string,r LocalFrozenRoster)([]*localReadySegment,error){
    out:=make([]*localReadySegment,0,len(r.Segments))
    for _,s:=range r.Segments{
        path:=filepath.Join(root,s.RelativePath)
        stream,err:=frozenStream(root,path);if err!=nil{return nil,err}
        version,err:=localSegmentVersion(stream,s.SchemaVersion);if err!=nil{return nil,err}
        if version==""{return nil,errors.New("C1 ready B: unsupported stream")}
        v:=&localReadySegment{LocalFrozenSegment:s,stream:stream,id:sensorsor.ID("frozen-import-segment-v1",r.SensorUUID,string(stream),s.SHA256),path:path,version:version,pending:map[string]localReadyBatch{}}
        ordinal:=int64(1)
        for _,b:=range s.Batches{v.pending[b.UUID]=localReadyBatch{LocalFrozenBatch:b,start:ordinal};ordinal+=int64(b.Records)}
        out=append(out,v)
    }
    return out,nil
}

// LocalReadyBOptions is independent of A and of the exhaustive replay B.
// The LISTEN/ledger connection is coordinator-only; Min/MaxSQLWorkers
// count actual proof workers, not the idle coordinator connection.
type LocalReadyBOptions struct {
    MinSQLWorkers,MaxSQLWorkers int
    MaxWait time.Duration
    Explain func(string,int,string)
    ReceiverReadyDir string // read-only receiver custody; no archive filesystem required
}
type localReadyJob struct{
    segment *localReadySegment
    batches []localReadyBatch
    records int
    bytes int64
}
const localReadyMaxBytes int64=4<<30 // aggregate outstanding original custody bytes; never a fill target

// Keep original batches intact. Split only for available parallel work or
// the 4 GiB custody-byte ceiling; no record-count transaction limit.
func localReadyTake(s *localReadySegment,ready []localReadyBatch,capacity,share int64)localReadyJob{
    j:=localReadyJob{segment:s}
    if capacity<=0{return j}
    limit:=min(capacity,localReadyMaxBytes)
    for _,p:=range ready{
        n:=int64(p.Bytes)
        if n>limit-j.bytes{break}
        if len(j.batches)>0&&j.bytes>=share{break}
        j.batches=append(j.batches,p);j.records+=p.Records;j.bytes+=n
    }
    return j
}

// Build a ready-only queue once per ledger discovery. Ordinal ordering is
// independent of the order PostgreSQL returns IDs or Go iterates maps.
type localReadyQueue struct{
    segment *localReadySegment
    batches []localReadyBatch
}
func localReadyQueues(segments []*localReadySegment,ready map[string]bool,pendingByID map[string]*localReadySegment)([]localReadyQueue,int64,error){
    bySegment:=make(map[*localReadySegment][]localReadyBatch)
    var bytes int64
    for id:=range ready{
        s:=pendingByID[id]
        if s==nil{return nil,0,errors.New("C1 ready B: unmatched durable identity")}
        b,ok:=s.pending[id]
        n:=int64(b.Bytes)
        if !ok||n<=0||n>localReadyMaxBytes||n>int64(1<<63-1)-bytes{return nil,0,errors.New("C1 ready B: invalid original custody byte count")}
        bytes+=n
        bySegment[s]=append(bySegment[s],b)
    }
    queues:=make([]localReadyQueue,0,len(bySegment))
    for _,s:=range segments{
        batch:=bySegment[s]
        if len(batch)==0{continue}
        sort.Slice(batch,func(i,j int)bool{return batch[i].start<batch[j].start})
        queues=append(queues,localReadyQueue{s,batch})
    }
    return queues,bytes,nil
}

func RunLocalCommitReadyB(parent context.Context,root string,r LocalFrozenRoster,manifest,socket,role string,maxWait time.Duration,onProgress func(BVerificationProgress))(LocalBResult,error){
    return RunLocalCommitReadyBAdaptive(parent,root,r,manifest,socket,role,LocalReadyBOptions{MinSQLWorkers:1,MaxSQLWorkers:32,MaxWait:maxWait},onProgress)
}

// A NOTIFY is a wakeup only. The coordinator discovers committed batch
// identities in a separate read-only connection. It assigns each original
// once; workers independently prove assigned groups in their own snapshots.
// No source payloads, writer plans or SQL writes cross this boundary.
func RunLocalCommitReadyBAdaptive(parent context.Context,root string,r LocalFrozenRoster,manifest,socket,role string,o LocalReadyBOptions,onProgress func(BVerificationProgress))(result LocalBResult,err error){
    if parent==nil||o.MaxWait<=0||o.MinSQLWorkers<1||o.MaxSQLWorkers<o.MinSQLWorkers||o.MaxSQLWorkers>32{return result,errors.New("C1 ready B: invalid worker bounds or deadline")}
    began:=time.Now()
    validate:=validateLocalFrozenInventory
    if o.ReceiverReadyDir!=""{root=o.ReceiverReadyDir;validate=validateLocalFrozenRoster}
    summary,err:=validate(parent,root,r,manifest);if err!=nil{return result,err}
    segments,err:=localReadySegments(root,r);if err!=nil{return result,err}
    if o.ReceiverReadyDir!=""{for _,s:=range segments{s.receiverDir=root;s.receiverSensorID=r.SensorID}}
    ctx,cancel:=context.WithCancel(parent);defer cancel()
    v,err:=OpenLocalPGVerifier(ctx,socket,role);if err!=nil{return result,err}
    defer v.Close(context.Background())
    if _,err=v.conn.Exec(ctx,"LISTEN pathfinder_c1_commit_ready");err!=nil{return result,err}
    jobs:=make(chan localReadyJob,o.MaxSQLWorkers*2)
    var mu sync.Mutex
    var outstanding atomic.Int64
    returned:=make(chan struct{},1)
    var failure error
    lastProgress:=time.Now()
    var explained sync.Map
    fail:=func(e error){if e==nil{return};mu.Lock();if failure==nil{failure=e;cancel()};mu.Unlock()}
    workers:=newLocalAdaptiveGroup(ctx,o.MinSQLWorkers,o.MaxSQLWorkers,func()int{return len(jobs)},func(retire <-chan struct{},busy func(bool)){
        w,e:=OpenLocalPGVerifier(ctx,socket,role);if e!=nil{fail(e);return}
        defer func(){c,stop:=context.WithTimeout(context.Background(),10*time.Second);defer stop();if e:=w.Close(c);e!=nil{fail(e)}}()
        for{
            if localRetired(retire){return}
            select{
            case <-ctx.Done():return
            case <-retire:return
            case j,ok:=<-jobs:
                if !ok{if ctx.Err()==nil{fail(w.VerifyFinalCatalog(ctx))};return}
                busy(true)
                proofCtx,stop:=context.WithTimeout(ctx,o.MaxWait)
                var explain func(string,int,string)
                if o.Explain!=nil{
                    // A plan on an empty clone does not represent a
                    // populated full-archive run. Sample each family at
                    // startup and later growth milestones, without a
                    // second execution of the verification query.
                    phase:=0
                    if r.Records>=1000000{
                        mu.Lock();verified:=result.VerifiedRecords;mu.Unlock()
                        if verified>=r.Records*9/10{phase=2}else if verified>=r.Records/2{phase=1}
                    }
                    key:=struct{stream sensoringest.Stream;phase int}{j.segment.stream,phase}
                    if _,seen:=explained.LoadOrStore(key,true);!seen{explain=o.Explain}
                }
                e=w.verifyReadyGroupWithPlan(proofCtx,r.SensorUUID,j.segment,j.batches,explain)
                stop();busy(false)
                if e!=nil{fail(fmt.Errorf("C1 ready B: segment %s group: %w",j.segment.id,e));return}
                mu.Lock()
                result.VerifiedBatches+=int64(len(j.batches))
                result.VerifiedRecords+=int64(j.records)
                summary.ByStream[j.segment.stream]+=int64(j.records)
                lastProgress=time.Now()
                if onProgress!=nil{onProgress(BVerificationProgress{Batches:result.VerifiedBatches,Records:result.VerifiedRecords,ExpectedRecords:r.Records,Elapsed:time.Since(began)})}
                mu.Unlock()
                outstanding.Add(-j.bytes)
                select{case returned<-struct{}{}:default:}
            }
        }
    })
    assigned:=0
    pendingByID:=make(map[string]*localReadySegment,r.Batches)
    for _,s:=range segments{for id:=range s.pending{pendingByID[id]=s}}
    dispatch:=func()error{
        var lastReconcile time.Time
        var hints []string
        for assigned<r.Batches{
            if e:=ctx.Err();e!=nil{return e}
            var ids []string
            // Initial scan closes the LISTEN/startup race. Periodic full
            // reconciliation recovers lost notifications, legacy empty
            // wakeups, and commits from a previous writer process.
            if time.Since(lastReconcile)>=5*time.Second{
                ids=make([]string,0,len(pendingByID))
                for id:=range pendingByID{ids=append(ids,id)}
                lastReconcile=time.Now()
            }else{
                seen:=make(map[string]bool,len(hints))
                for _,id:=range hints{if pendingByID[id]!=nil&&!seen[id]{ids=append(ids,id);seen[id]=true}}
            }
            hints=nil
            ready:=make(map[string]bool)
            if len(ids)>0{
            rows,e:=v.conn.Query(ctx,"SELECT batch_id::text FROM pathfinder.sensor_batch_index_completion WHERE batch_id=ANY($1::text[]::uuid[])",ids)
            if e!=nil{return e}
            for rows.Next(){var id string;if e=rows.Scan(&id);e!=nil{rows.Close();return e};ready[id]=true}
            e=rows.Err();rows.Close();if e!=nil{return e}
            }
            // Construct ready-only queues once rather than repeatedly scanning
            // all segment originals (including ones already assigned).
            queues,readyBytes,e:=localReadyQueues(segments,ready,pendingByID)
            if e!=nil{return e}
            for len(queues)>0{
                if e:=ctx.Err();e!=nil{return e}
                before:=assigned
                // Same dynamic byte share, recalculated once per round.
                workers:=int64(o.MaxSQLWorkers)
                share:=max(int64(1),readyBytes/workers)
                if readyBytes%workers!=0{share++}
                remaining:=queues[:0]
                for _,q:=range queues{
                    s:=q.segment
                    j:=localReadyTake(s,q.batches,localReadyMaxBytes-outstanding.Load(),share)
                    if len(j.batches)>0{
                        outstanding.Add(j.bytes)
                        select{
                        case <-ctx.Done():outstanding.Add(-j.bytes);return ctx.Err()
                        case jobs<-j:
                        }
                        for _,b:=range j.batches{delete(s.pending,b.UUID);delete(pendingByID,b.UUID)}
                        assigned+=len(j.batches)
                        readyBytes-=j.bytes
                        q.batches=q.batches[len(j.batches):]
                    }
                    if len(q.batches)>0{remaining=append(remaining,q)}
                }
                // Release consumed queue references; the job owns its
                // copied batch descriptors until independent proof succeeds.
                clear(queues[len(remaining):])
                queues=remaining
                if assigned==before{
                    // A proof may have returned its credits between the
                    // capacity check and this branch. Every original was
                    // validated to fit the full ceiling, so retry.
                    if outstanding.Load()==0{continue}
                    select{case <-ctx.Done():return ctx.Err();case <-returned:}
                }
            }
            if readyBytes!=0{return errors.New("C1 ready B: ready custody accounting mismatch")}
            if assigned==r.Batches{break}
            mu.Lock();stalled:=time.Since(lastProgress)>o.MaxWait;mu.Unlock()
            if stalled{return errors.New("C1 ready B: no durable proof progress within deadline")}
            wait,stop:=context.WithTimeout(ctx,time.Second)
            note,e:=v.conn.WaitForNotification(wait);stop()
            if e!=nil&&!errors.Is(e,context.DeadlineExceeded){return e}
            if note!=nil&&note.Payload!=""{hints=strings.Split(note.Payload,",")}
            // Empty payloads remain compatible with old writers. They
            // are wakeups only; the scheduled reconciliation is authoritative.
        }
        return nil
    }
    if e:=dispatch();e!=nil{fail(e)}
    close(jobs)
    stats:=workers.drain()
    result.WorkersOpened=stats.Started;result.PeakWorkers=stats.Peak;result.WorkersRetired=stats.Retired
    if failure!=nil{return result,failure}
    if err=parent.Err();err!=nil{return result,err}
    if outstanding.Load()!=0{return result,errors.New("C1 ready B: outstanding custody credit mismatch")}
    if result.VerifiedRecords!=r.Records||result.VerifiedBatches!=int64(r.Batches){return result,errors.New("C1 ready B: source totals mismatch")}
    if err=v.VerifyFinalCatalog(parent);err!=nil{return result,err}
    if _,err=validate(parent,root,r,manifest);err!=nil{return result,err}
    summary.Files=r.Files;summary.Batches=r.Batches;summary.Records=r.Records
    result.Source=summary;result.Elapsed=time.Since(began)
    return result,nil
}

func(v *LocalPGVerifier)verifyReadyGroupWithPlan(ctx context.Context,sensor string,s *localReadySegment,group []localReadyBatch,explain func(string,int,string))error{
    if len(group)==0{return errors.New("C1 ready B: empty group")}
    var preserved time.Time
    segmentRef:=s.path
    if s.receiverDir==""{
        info,err:=os.Lstat(s.path);if err!=nil{return err}
        if !info.Mode().IsRegular()||info.Size()!=s.StoredBytes{return errors.New("C1 ready B: source metadata changed")}
        preserved=info.ModTime().UTC()
    }else{segmentRef=receiverSegmentReference(s)}
    ids,wires,hashes,refs:=make([]string,0,len(group)),make([]string,0,len(group)),make([]string,0,len(group)),make([]string,0,len(group))
    counts,sizes,starts:=make([]int64,0,len(group)),make([]int64,0,len(group)),make([]int64,0,len(group))
    timestamps:=make([]time.Time,0,len(group))
    for _,b:=range group{
        ref:=fmt.Sprintf("frozen-replay:%s#%s",s.path,b.WireID)
        stamp:=preserved
        if s.receiverDir!=""{
            key,err:=sensoringest.ReadyKey(s.receiverSensorID,s.stream,b.WireID);if err!=nil{return err}
            receipt,err:=sensoringest.ReadReadyReceipt(s.receiverDir,key);if err!=nil{return err}
            if err=checkReceiverReceipt(LocalFrozenRoster{SensorID:s.receiverSensorID},s,b,receipt);err!=nil{return err}
            ref=receiverBatchReference(key);stamp=receipt.PreservedAt
        }
        ids=append(ids,b.UUID);wires=append(wires,b.WireID);hashes=append(hashes,b.SHA256);refs=append(refs,ref)
        counts=append(counts,int64(b.Records));sizes=append(sizes,int64(b.Bytes));starts=append(starts,b.start);timestamps=append(timestamps,localPGTime(stamp))
    }
    tx,err:=v.conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.RepeatableRead,AccessMode:pgx.ReadOnly});if err!=nil{return err}
    defer tx.Rollback(context.Background())
    var ok bool
    // Check immutable segment identity and all original completion
    // metadata in one statement on the same independent snapshot.
    var segmentOK bool
    if err=tx.QueryRow(ctx,`WITH e AS (
        SELECT * FROM unnest($1::text[],$2::text[],$3::text[],$4::text[],$5::bigint[],$6::bigint[],$11::timestamptz[]) AS x(id,wire,hash,ref,n,bytes,stamp)
    ), segment_check AS (
        SELECT count(*)=1 AND COALESCE(bool_and(segment_id=$10::text::uuid AND sensor_id=$7::text::uuid AND stream=$8
            AND source_filename=$12 AND stored_sha256=$13 AND stored_bytes=$14 AND record_count=$15 AND custody_reference=$16),false) AS ok
        FROM pathfinder.sensor_segment WHERE segment_id=$10::text::uuid OR (sensor_id=$7::text::uuid AND stream=$8 AND stored_sha256=$13)
    ), batch_check AS (
        SELECT count(*)=cardinality($1::text[]) AND COALESCE(bool_and(
            b.batch_id=e.id::uuid AND b.sensor_id=$7::text::uuid AND b.stream=$8 AND b.wire_batch_id=e.wire
            AND b.schema_version=$9 AND b.payload_sha256=e.hash AND b.custody_reference=e.ref
            AND b.record_count=e.n AND b.payload_bytes=e.bytes AND b.segment_id=$10::text::uuid
            AND b.preserved_at=e.stamp AND c.indexed_record_count=e.n AND c.indexer_version='sensorsor-copy-v1'),false) AS ok
        FROM e JOIN pathfinder.sensor_batch b ON b.batch_id=e.id::uuid
        JOIN pathfinder.sensor_batch_index_completion c ON c.batch_id=b.batch_id
    ) SELECT segment_check.ok,batch_check.ok FROM segment_check CROSS JOIN batch_check`,
        ids,wires,hashes,refs,counts,sizes,sensor,string(s.stream),s.version,s.id,timestamps,
        filepath.Base(s.path),s.SHA256,s.StoredBytes,s.Records,segmentRef).Scan(&segmentOK,&ok);err!=nil{return err}
    if !segmentOK{return errors.New("C1 ready B: segment custody mismatch")}
    if !ok{return errors.New("C1 ready B: original batch or completion metadata mismatch")}
    table,err:=readbackBase(string(s.stream));if err!=nil{return err}
    // A single bounded parent scan supplies both the ordinal proof and
    // child coverage. Do not materialize large raw JSONB records twice.
    q,err:=localReadyCoverageSQL(table);if err!=nil{return err}
    args:=[]any{ids,counts,starts,sensor,string(s.stream)}
    if explain!=nil{
        var plan string
        // EXPLAIN only: no extra table execution, no ANALYZE or SQL writes.
        if err=tx.QueryRow(ctx,"EXPLAIN (FORMAT JSON, COSTS TRUE) "+q,args...).Scan(&plan);err!=nil{return err}
        n:=0;for _,b:=range group{n+=b.Records}
        explain(table,n,plan)
    }
    coverageStart:=time.Now()
    if err=tx.QueryRow(ctx,q,args...).Scan(&ok);err!=nil{return err}
    if explain!=nil{n:=0;for _,b:=range group{n+=b.Records};fmt.Printf("PATHFINDER_C1_B_COVERAGE_TIMING table=%s records=%d elapsed_seconds=%.6f\n",table,n,time.Since(coverageStart).Seconds())}
    if !ok{return errors.New("C1 ready B: parent ordinal, timestamp or child coverage mismatch")}
    return tx.Commit(ctx)
}

// Preserve every old parent and child coverage predicate, but reuse a
// narrow materialized parent relation. Unexpected children are checked
// too: a FULL JOIN compares expected nonempty child groups against actual
// groups, even when the parent has no DNS object at all.
func localReadyCoverageSQL(table string)(string,error){
    extra,materialize,childCTE,childProof:="","NOT MATERIALIZED","",""
    switch table{
    case "sensor_observation":
        extra=",d.observation_id,CASE d.raw_record->>'schema_version' WHEN '6' THEN d.raw_record->'dns' ELSE d.raw_record#>'{observed,dns}' END AS dns"
        materialize="MATERIALIZED"
        childCTE=`, parent_bounds AS (
            SELECT min(observed_at) AS lo,max(observed_at) AS hi FROM p
        ), expected_child AS (
            SELECT p.observed_at,p.observation_id,x.kind,x.n
            FROM p CROSS JOIN LATERAL (VALUES
              ('question',jsonb_array_length(coalesce(nullif(p.dns->'questions','null'::jsonb),'[]'::jsonb))),
              ('answer',jsonb_array_length(coalesce(nullif(p.dns->'answers','null'::jsonb),'[]'::jsonb))),
              ('authority',jsonb_array_length(coalesce(nullif(p.dns->'authorities','null'::jsonb),'[]'::jsonb))),
              ('additional',jsonb_array_length(coalesce(nullif(p.dns->'additionals','null'::jsonb),'[]'::jsonb)))
            ) x(kind,n) WHERE p.dns IS NOT NULL AND x.n>0
        ), actual_child AS (
            SELECT d.observation_at AS observed_at,d.observation_id,'question'::text AS kind,
                count(*) n,min(d.question_ordinal) lo,max(d.question_ordinal) hi
            FROM pathfinder.sensor_dns_question d JOIN p ON (d.observation_at,d.observation_id)=(p.observed_at,p.observation_id)
            WHERE d.observation_at BETWEEN (SELECT lo FROM parent_bounds) AND (SELECT hi FROM parent_bounds)
            GROUP BY 1,2
            UNION ALL
            SELECT d.observation_at,d.observation_id,d.section::text,count(*),min(d.record_ordinal),max(d.record_ordinal)
            FROM pathfinder.sensor_dns_record d JOIN p ON (d.observation_at,d.observation_id)=(p.observed_at,p.observation_id)
            WHERE d.observation_at BETWEEN (SELECT lo FROM parent_bounds) AND (SELECT hi FROM parent_bounds)
            GROUP BY 1,2,3
        )`
        childProof=` AND NOT EXISTS(
            SELECT 1 FROM expected_child e FULL JOIN actual_child a USING(observed_at,observation_id,kind)
            WHERE e.n IS DISTINCT FROM a.n OR a.lo IS DISTINCT FROM 0 OR a.hi IS DISTINCT FROM a.n-1
        )`
    case "sensor_identity_snapshot":
        extra=",d.snapshot_id,jsonb_array_length(coalesce(nullif(d.raw_record->'endpoints','null'::jsonb),'[]'::jsonb)) AS endpoints"
        materialize="MATERIALIZED"
        childCTE=`, actual_child AS (
            SELECT d.snapshot_id,count(*) n,min(d.endpoint_ordinal) lo,max(d.endpoint_ordinal) hi
            FROM pathfinder.sensor_identity_endpoint d JOIN p USING(snapshot_id) GROUP BY 1
        )`
        childProof=` AND NOT EXISTS(
            SELECT 1 FROM p LEFT JOIN actual_child a USING(snapshot_id)
            WHERE coalesce(a.n,0)<>p.endpoints OR (a.n>0 AND (a.lo<>0 OR a.hi<>a.n-1))
        )`
    case "sensor_conntrack_event","sensor_health":
    default:return "",errors.New("C1 ready B: unsupported coverage table")
    }
    return `WITH e AS (SELECT * FROM unnest($1::text[],$2::bigint[],$3::bigint[]) AS x(id,n,start)),
        p AS `+materialize+` (
            SELECT d.batch_id,d.record_ordinal,d.observed_at,
                (d.sensor_id=$4::text::uuid AND d.stream=$5 AND d.segment_record_ordinal IS NOT NULL
                    AND d.segment_record_ordinal=e.start+d.record_ordinal-1) IS TRUE AS valid`+extra+`
            FROM pathfinder.`+table+` d JOIN e ON d.batch_id=e.id::uuid
            WHERE d.batch_id=ANY($1::text[]::uuid[])
        ), parent_counts AS (
            SELECT batch_id,count(*) AS n,count(DISTINCT record_ordinal) AS distinct_n,
                min(record_ordinal) AS lo,max(record_ordinal) AS hi,min(observed_at) AS first_seen,max(observed_at) AS last_seen,
                bool_and(valid) AS valid FROM p GROUP BY batch_id
        )`+childCTE+`
        SELECT count(*)=cardinality($1::text[]) AND COALESCE(bool_and(p.n=e.n AND p.distinct_n=e.n AND p.lo=1 AND p.hi=e.n AND p.valid
            AND p.first_seen=b.first_observed_at AND p.last_seen=b.last_observed_at),false)`+childProof+`
        FROM e JOIN parent_counts p ON p.batch_id=e.id::uuid JOIN pathfinder.sensor_batch b ON b.batch_id=p.batch_id`,nil
}
