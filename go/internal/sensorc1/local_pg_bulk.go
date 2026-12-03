package sensorc1

import (
    "context"
    "errors"
    "fmt"
    "sort"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/go/internal/sensorsor"
    "github.com/jackc/pgx/v5"
)

// One SQL unit initially contains originals from exactly one segment.
// This limits segment-registration contention without serializing unrelated
// segments. The scheduler may split a 250K group into several SQL units.
// Runtime integration remains separate from this transaction primitive.
type localBulkCommitResult struct {
    NewBatches, ReplayedBatches, NewRecords, ReplayedRecords int64
    EvidenceRows, CopyCalls int64
    InspectTime, CopyTime, CommitTime time.Duration
}

func(w *LocalPGWriter)validateBulkOriginal(b sensorsor.BatchSQL)error{
    if err:=b.Validate();err!=nil{return err}
    base,err:=readbackBase(b.Stream);if err!=nil{return err}
    for name,table:=range b.Evidence.Tables{
        allowed:=name==base || (base=="sensor_observation"&&(name=="sensor_dns_question"||name=="sensor_dns_record")) ||
            (base=="sensor_identity_snapshot"&&name=="sensor_identity_endpoint")
        if !allowed||table==nil||table.Table!=name||len(table.Names)!=len(w.types[name]){
            return fmt.Errorf("C1 local SQL: invalid projection table %s",name)
        }
        if b.Evidence.IsNative()!=(table.NativeRows!=nil)|| (table.NativeRows!=nil&&len(table.Rows)!=0){return errors.New("C1 local SQL: mixed native and historical projection")}
        for i,col:=range sensorsor.Schema[name]{if table.Names[i]!=col{return errors.New("C1 local SQL: column order changed")}}
    }
    parent:=b.Evidence.Tables[base]
    if parent==nil||parent.RowCount()!=b.Evidence.Count{return errors.New("C1 local SQL: incomplete parent projection")}
    return nil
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
    tag,err:=tx.Exec(ctx,`INSERT INTO pathfinder.sensor_batch_index_completion
        (batch_id,indexed_record_count,indexer_version)
        SELECT batch_id::uuid,record_count,'sensorsor-copy-v1'
        FROM unnest($1::text[],$2::bigint[]) AS x(batch_id,record_count)`,ids,counts)
    if err!=nil{return err}
    if tag.RowsAffected()!=int64(len(plans)){return errors.New("C1 bulk SQL: incomplete completion insert")}
    return nil
}

func localBulkBatchLock(b sensorsor.BatchSQL)string{
    return "sensor-index-v1:"+b.SensorUUID+":"+b.Stream+":"+b.WireBatchID
}

func(w *LocalPGWriter)commitBulk(ctx context.Context,plans []sensorsor.BatchSQL)(result localBulkCommitResult,err error){
    if w==nil||w.conn==nil||ctx==nil||len(plans)==0{return result,errors.New("C1 bulk SQL: missing worker or original plans")}
    group,e:=newLocalBulkGroup(defaultLocalBulkLimits());if e!=nil{return result,e}
    first:=plans[0]
    at:=time.Now()
    keys:=make(map[string]bool,len(plans))
    for _,b:=range plans{
        if err=w.validateBulkOriginal(b);err!=nil{return result,err}
        if b.SensorUUID!=first.SensorUUID||b.Stream!=first.Stream||b.SegmentUUID!=first.SegmentUUID||
            b.SegmentSHA!=first.SegmentSHA||b.SegmentFilename!=first.SegmentFilename||
            b.SegmentBytes!=first.SegmentBytes||b.SegmentRecords!=first.SegmentRecords||
            b.SegmentReference!=first.SegmentReference{return result,errors.New("C1 bulk SQL: mixed segment metadata")}
        key:=localBulkBatchLock(b)
        if keys[key]{return result,errors.New("C1 bulk SQL: duplicate natural batch identity")}
        keys[key]=true
        ok,e:=group.tryAdd(b,at)
        if e!=nil{return result,e};if !ok{return result,errors.New("C1 bulk SQL: unit exceeds group limits")}
    }
    // All cooperating bulk transactions acquire batch locks in the same
    // order. A legacy single-batch transaction only takes one such lock.
    ordered:=append([]sensorsor.BatchSQL(nil),plans...)
    sort.Slice(ordered,func(i,j int)bool{return localBulkBatchLock(ordered[i])<localBulkBatchLock(ordered[j])})
    tx,err:=w.conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted})
    if err!=nil{return result,err}
    defer tx.Rollback(context.Background())
    began:=time.Now()
    for _,b:=range ordered{
        if _,err=tx.Exec(ctx,"SELECT pg_advisory_xact_lock(hashtextextended($1,0))",localBulkBatchLock(b));err!=nil{return result,err}
    }
    fresh:=make([]sensorsor.BatchSQL,0,len(ordered))
    for _,b:=range ordered{
        var state string
        if err=tx.QueryRow(ctx,pgInspectQuery(b)).Scan(&state);err!=nil{return result,err}
        switch SQLBatchState(state){
        case SQLComplete:result.ReplayedBatches++;result.ReplayedRecords+=int64(b.Evidence.Count)
        case SQLNew:fresh=append(fresh,b)
        default:return result,fmt.Errorf("C1 bulk SQL: refuse %s original %s",state,b.BatchUUID)
        }
    }
    result.InspectTime=time.Since(began)
    if len(fresh)>0{
        if err=registerBulkSegment(ctx,tx,fresh[0]);err!=nil{return result,err}
        if err=registerBulkBatches(ctx,tx,fresh);err!=nil{return result,err}
    }
    cache:=make(localValueCache)
    for _,name:=range localCopyOrder{
        oids:=w.types[name]
        vals:=make([]any,len(oids))
        err=localBulkCopyUnits(fresh,name,func(unit localBulkCopyUnit)error{
            spanIndex,offset:=0,0
            began:=time.Now()
            n,e:=tx.CopyFrom(ctx,pgx.Identifier{"pathfinder",name},sensorsor.Schema[name],pgx.CopyFromSlice(unit.rows,func(i int)([]any,error){
                if spanIndex>=len(unit.spans){return nil,errors.New("C1 bulk SQL: exhausted COPY spans")}
                span:=unit.spans[spanIndex]
                index:=span.start+offset
                table:=span.table
                if table.NativeRows!=nil{
                    row:=table.NativeRows[index]
                    if len(row)!=len(oids){return nil,errors.New("C1 bulk SQL: invalid native row width")}
                    for j,cell:=range row{v,e:=localNativeCopyValue(cache,oids[j],cell);if e!=nil{return nil,e};vals[j]=v}
                }else{
                    row:=table.Rows[index]
                    if len(row)!=len(oids){return nil,errors.New("C1 bulk SQL: invalid legacy row width")}
                    for j,cell:=range row{v,e:=cache.value(oids[j],cell);if e!=nil{return nil,e};vals[j]=v}
                }
                offset++
                if span.start+offset==span.end{spanIndex++;offset=0}
                return vals,nil
            }))
            result.CopyTime+=time.Since(began)
            if e!=nil{return e}
            if n!=int64(unit.rows)||spanIndex!=len(unit.spans){return errors.New("C1 bulk SQL: incomplete COPY unit")}
            result.CopyCalls++;result.EvidenceRows+=n
            return nil
        })
        if err!=nil{return result,err}
    }
    if err=completeBulkBatches(ctx,tx,fresh);err!=nil{return result,err}
    began=time.Now()
    if err=tx.Commit(ctx);err!=nil{return localBulkCommitResult{},fmt.Errorf("C1 bulk SQL: commit uncertain; reconcile every original: %w",err)}
    result.CommitTime=time.Since(began)
    for _,b:=range fresh{result.NewBatches++;result.NewRecords+=int64(b.Evidence.Count)}
    return result,nil
}
