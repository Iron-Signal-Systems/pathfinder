package sensorc1

import (
    "context"
    "errors"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
    "github.com/jackc/pgx/v5"
)

// Shared metrics for native A and bounded COPY helpers; the current relational
// stage owns SQL transaction admission, execution and commit.
type localBulkCommitResult struct {
    NewBatches, ReplayedBatches, NewRecords, ReplayedRecords int64
    EvidenceRows, CopyCalls int64
    InspectTime, CopyTime, CommitTime time.Duration
    MetadataTime, CompletionTime, TransactionTime time.Duration
    SourceSummaryTime, SourceProjectionTime, CopyPreparationTime time.Duration
    ProjectionWindows int
    CopyBytes int64
    CopyTables map[string]localBulkTableMetrics
}

type localBulkTableMetrics struct{
    Rows,Calls,Bytes int64
    Time time.Duration
}

func registerBulkSegment(ctx context.Context,tx pgx.Tx,b sensorsor.BatchSQL)(err error){
    // Concurrent original batches may register the same immutable segment.
    // PostgreSQL has BOTH a primary UUID and a natural source/hash key.
    // Targetless DO NOTHING handles either unique-index race; the following
    // exact metadata comparison is mandatory and rejects genuine conflicts.
    if _,err=tx.Exec(ctx,`INSERT INTO pathfinder.sensor_segment
       (segment_id,sensor_id,stream,source_filename,stored_sha256,stored_bytes,record_count,custody_reference)
       VALUES ($1::text::uuid,$2::text::uuid,$3,$4,$5,$6,$7,$8)
       ON CONFLICT DO NOTHING`,
       b.SegmentUUID,b.SensorUUID,b.Stream,b.SegmentFilename,b.SegmentSHA,b.SegmentBytes,b.SegmentRecords,b.SegmentReference);err!=nil{return err}
    // A fresh READ COMMITTED statement sees a concurrent winning registration.
    // Never infer equivalence from a skipped insert or suppress a mismatch.
    var segmentOK bool
    if err=tx.QueryRow(ctx,`SELECT EXISTS(SELECT 1 FROM pathfinder.sensor_segment
       WHERE segment_id=$1::text::uuid AND sensor_id=$2::text::uuid AND stream=$3
       AND source_filename=$4 AND stored_sha256=$5 AND stored_bytes=$6
       AND record_count=$7 AND custody_reference=$8)`,
       b.SegmentUUID,b.SensorUUID,b.Stream,b.SegmentFilename,b.SegmentSHA,b.SegmentBytes,b.SegmentRecords,b.SegmentReference).Scan(&segmentOK);err!=nil{return err}
    if !segmentOK{return errors.New("C1 local SQL: source segment conflict")}
    return nil
}

// Insert the exact original-batch metadata as one parameterized set, not
// one request per batch. The input is already validated and lock-fenced.
func registerBulkBatches(ctx context.Context,tx pgx.Tx,plans []sensorsor.BatchSQL)error{
    if len(plans)==0{return nil}
    ids,wire,schemas,hashes,refs:=make([]string,0,len(plans)),make([]string,0,len(plans)),make([]string,0,len(plans)),make([]string,0,len(plans)),make([]string,0,len(plans))
    sizes,counts:=make([]int64,0,len(plans)),make([]int64,0,len(plans))
    preserved,first,last:=make([]time.Time,0,len(plans)),make([]time.Time,0,len(plans)),make([]time.Time,0,len(plans))
    for _,b:=range plans{
        ids=append(ids,b.BatchUUID);wire=append(wire,b.WireBatchID);schemas=append(schemas,b.SchemaVersion)
        hashes=append(hashes,b.SHA);refs=append(refs,b.Reference)
        sizes=append(sizes,int64(b.Bytes));counts=append(counts,int64(b.Evidence.Count))
        preserved=append(preserved,localPGTime(b.PreservedAt));first=append(first,localPGTime(b.Evidence.First));last=append(last,localPGTime(b.Evidence.Last))
    }
    tag,err:=tx.Exec(ctx,`INSERT INTO pathfinder.sensor_batch
        (batch_id,sensor_id,stream,wire_batch_id,schema_version,payload_sha256,payload_bytes,
        record_count,preserved_at,custody_reference,segment_id,first_observed_at,last_observed_at)
        SELECT x.batch_id::uuid,$1::text::uuid,$2,x.wire_id,x.schema_version,x.payload_hash,x.payload_size,
        x.record_count,x.preserved_at,x.custody_ref,$3::text::uuid,x.first_seen,x.last_seen
        FROM unnest($4::text[],$5::text[],$6::text[],$7::text[],$8::bigint[],$9::bigint[],
          $10::timestamptz[],$11::text[],$12::timestamptz[],$13::timestamptz[])
        AS x(batch_id,wire_id,schema_version,payload_hash,payload_size,record_count,preserved_at,custody_ref,first_seen,last_seen)`,
        plans[0].SensorUUID,plans[0].Stream,plans[0].SegmentUUID,
        ids,wire,schemas,hashes,sizes,counts,preserved,refs,first,last)
    if err!=nil{return err}
    if tag.RowsAffected()!=int64(len(plans)){return errors.New("C1 bulk SQL: incomplete metadata insert")}
    return nil
}

func completeBulkBatches(ctx context.Context,tx pgx.Tx,plans []sensorsor.BatchSQL)error{
    if len(plans)==0{return nil}
    ids:=make([]string,0,len(plans))
    counts:=make([]int64,0,len(plans))
    for _,b:=range plans{ids=append(ids,b.BatchUUID);counts=append(counts,int64(b.Evidence.Count))}
    // Publish notifications directly from the completion rows inserted
    // by this transaction. No second identity array or extra SQL trip.
    // Each notification is under PostgreSQL's 8 KiB payload limit.
    var completed int64
    err:=tx.QueryRow(ctx,`WITH inserted AS (
        INSERT INTO pathfinder.sensor_batch_index_completion
            (batch_id,indexed_record_count,indexer_version)
        SELECT batch_id::uuid,record_count,'sensorsor-copy-v1'
        FROM unnest($1::text[],$2::bigint[]) AS x(batch_id,record_count)
        RETURNING batch_id
    ), chunks AS (
        SELECT string_agg(batch_id::text,',' ORDER BY ord) AS payload,count(*) AS n
        FROM (SELECT batch_id,row_number() OVER (ORDER BY batch_id) AS ord FROM inserted) x
        GROUP BY (ord-1)/200
    ), notices AS MATERIALIZED (
        SELECT pg_notify('pathfinder_c1_commit_ready',payload),n FROM chunks
    )
    SELECT coalesce(sum(n),0)::bigint FROM notices`,ids,counts).Scan(&completed)
    if err!=nil{return err}
    if completed!=int64(len(plans)){return errors.New("C1 bulk SQL: incomplete completion insert")}
    return nil
}

func localBulkBatchLock(b sensorsor.BatchSQL)string{
    return "sensor-index-v1:"+b.SensorUUID+":"+b.Stream+":"+b.WireBatchID
}

// Order by the actual 64-bit lock key (not its preimage) and deduplicate
// hash collisions. Keep the lock and subsequent inspection in separate
// READ COMMITTED statements so inspection sees a concurrent winner.
func lockBulkOriginals(ctx context.Context,tx pgx.Tx,plans []sensorsor.BatchSQL)error{
    keys:=make([]string,0,len(plans))
    for _,b:=range plans{keys=append(keys,localBulkBatchLock(b))}
    _,err:=tx.Exec(ctx,`SELECT pg_advisory_xact_lock(k) FROM
      (SELECT DISTINCT hashtextextended(v,0) AS k FROM unnest($1::text[]) AS x(v)) AS locks
      ORDER BY k`,keys)
    return err
}

// Preserve pgInspectQuery's primary and natural identity conflict checks.
// The common segment is checked once; every original has its own result.
func inspectBulkOriginals(ctx context.Context,tx pgx.Tx,plans []sensorsor.BatchSQL)([]SQLBatchState,bool,error){
    b:=plans[0]
    ids,wires,schemas,hashes,refs:=make([]string,0,len(plans)),make([]string,0,len(plans)),make([]string,0,len(plans)),make([]string,0,len(plans)),make([]string,0,len(plans))
    sizes,counts:=make([]int64,0,len(plans)),make([]int64,0,len(plans))
    first,last:=make([]time.Time,0,len(plans)),make([]time.Time,0,len(plans))
    for _,p:=range plans{
        ids=append(ids,p.BatchUUID);wires=append(wires,p.WireBatchID);schemas=append(schemas,p.SchemaVersion)
        hashes=append(hashes,p.SHA);refs=append(refs,p.Reference);sizes=append(sizes,int64(p.Bytes));counts=append(counts,int64(p.Evidence.Count))
        first=append(first,localPGTime(p.Evidence.First));last=append(last,localPGTime(p.Evidence.Last))
    }
    rows,err:=tx.Query(ctx,`WITH expected AS (
      SELECT * FROM unnest($9::text[],$10::text[],$11::text[],$12::text[],
        $13::bigint[],$14::bigint[],$15::text[],$16::timestamptz[],$17::timestamptz[])
      WITH ORDINALITY AS x(id,wire,schema_version,payload_hash,payload_size,record_count,ref,first_seen,last_seen,ord)
    ), segment_check AS MATERIALIZED (
      SELECT count(*)=1 AS present, count(*)>1 OR COALESCE(bool_or(
        s.segment_id IS DISTINCT FROM $3::text::uuid OR s.sensor_id IS DISTINCT FROM $1::text::uuid
        OR s.stream IS DISTINCT FROM $2 OR s.source_filename IS DISTINCT FROM $4
        OR s.stored_sha256 IS DISTINCT FROM $5 OR s.stored_bytes IS DISTINCT FROM $6::bigint
        OR s.record_count IS DISTINCT FROM $7::bigint OR s.custody_reference IS DISTINCT FROM $8),false) AS conflict
      FROM pathfinder.sensor_segment s WHERE s.segment_id=$3::text::uuid
        OR (s.sensor_id=$1::text::uuid AND s.stream=$2 AND s.stored_sha256=$5)
    )
    SELECT e.ord,CASE WHEN s.conflict OR c.n>1 OR c.conflict THEN 'conflict'
      WHEN c.partial THEN 'partial' WHEN c.complete THEN 'complete' ELSE 'new' END, s.present
    FROM expected e CROSS JOIN segment_check s
    CROSS JOIN LATERAL (
      SELECT count(*) AS n,COALESCE(bool_or(
        b.batch_id IS DISTINCT FROM e.id::uuid OR b.sensor_id IS DISTINCT FROM $1::text::uuid
        OR b.stream IS DISTINCT FROM $2 OR b.wire_batch_id IS DISTINCT FROM e.wire
        OR b.schema_version IS DISTINCT FROM e.schema_version OR b.payload_sha256 IS DISTINCT FROM e.payload_hash
        OR b.payload_bytes IS DISTINCT FROM e.payload_size OR b.record_count IS DISTINCT FROM e.record_count
        OR b.segment_id IS DISTINCT FROM $3::text::uuid OR b.custody_reference IS DISTINCT FROM e.ref
        OR b.first_observed_at IS DISTINCT FROM e.first_seen OR b.last_observed_at IS DISTINCT FROM e.last_seen
        OR (c.indexed_record_count IS NOT NULL AND c.indexed_record_count<>e.record_count)),false) AS conflict,
        COALESCE(bool_or(c.indexed_record_count IS NULL),false) AS partial,
        COALESCE(bool_or(c.indexed_record_count=e.record_count),false) AS complete
      FROM pathfinder.sensor_batch b LEFT JOIN pathfinder.sensor_batch_index_completion c ON c.batch_id=b.batch_id
      WHERE b.batch_id=e.id::uuid OR (b.sensor_id=$1::text::uuid AND b.stream=$2 AND b.wire_batch_id=e.wire)
    ) c ORDER BY e.ord`,b.SensorUUID,b.Stream,b.SegmentUUID,b.SegmentFilename,b.SegmentSHA,b.SegmentBytes,b.SegmentRecords,b.SegmentReference,
        ids,wires,schemas,hashes,sizes,counts,refs,first,last)
    if err!=nil{return nil,false,err}
    defer rows.Close()
    states:=make([]SQLBatchState,0,len(plans))
    var segmentPresent bool
    for rows.Next(){
        var ord int64
        var state string
        if err=rows.Scan(&ord,&state,&segmentPresent);err!=nil{return nil,false,err}
        if ord!=int64(len(states)+1)||ord>int64(len(plans)){return nil,false,errors.New("C1 bulk SQL: invalid inspection membership")}
        states=append(states,SQLBatchState(state))
    }
    if err=rows.Err();err!=nil{return nil,false,err}
    if len(states)!=len(plans){return nil,false,errors.New("C1 bulk SQL: missing inspection results")}
    return states,segmentPresent,nil
}

