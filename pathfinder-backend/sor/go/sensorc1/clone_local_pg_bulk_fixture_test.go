package sensorc1

// Predecessor multi-original direct SQL transaction executor (regression only).
import (
    "context"
    "errors"
    "fmt"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
    "github.com/jackc/pgx/v5"
)

func(w *LocalPGWriter)validateBulkOriginal(b sensorsor.BatchSQL)error{
    if err:=b.Validate();err!=nil{return err}
    base,err:=readbackBase(b.Stream);if err!=nil{return err}
    if b.Evidence.IsRelational()!=w.relational{return errors.New("C1 bulk: projection mode mismatch")}
    for name,table:=range b.Evidence.Tables{
        allowed:=localAllowedTable(base,name,w.relational)
        if !allowed||table==nil||table.Table!=name||len(table.Names)!=len(w.types[name]){
            return fmt.Errorf("C1 local SQL: invalid projection table %s",name)
        }
        if b.Evidence.IsNative()!=(table.NativeRows!=nil)|| (table.NativeRows!=nil&&len(table.Rows)!=0){return errors.New("C1 local SQL: mixed native and historical projection")}
        for i,col:=range localSchema(w.relational)[name]{if table.Names[i]!=col{return errors.New("C1 local SQL: column order changed")}}
    }
    parent:=b.Evidence.Tables[base]
    if parent==nil||parent.RowCount()!=b.Evidence.Count{return errors.New("C1 local SQL: incomplete parent projection")}
    return nil
}

func(w *LocalPGWriter)commitBulk(ctx context.Context,plans []sensorsor.BatchSQL)(result localBulkCommitResult,err error){
    if w==nil||w.conn==nil||ctx==nil||len(plans)==0{return result,errors.New("C1 bulk SQL: missing worker or original plans")}
    group,e:=newLocalBulkGroup(defaultLocalBulkLimits());if e!=nil{return result,e}
    at:=time.Now()
    for _,b:=range plans{
        ok,e:=group.tryAdd(b,at);if e!=nil{return result,e}
        if !ok{return result,errors.New("C1 bulk SQL: unit exceeds group limits")}
    }
    return w.commitBulkGroup(ctx,group)
}

// The group owns immutable, already measured plans. Do not remeasure rows
// at the SQL boundary. Only membership and SQL projection contracts are checked.
func(w *LocalPGWriter)commitBulkGroup(ctx context.Context,group *localBulkGroup)(result localBulkCommitResult,err error){
    if w==nil||w.conn==nil||ctx==nil||group==nil||len(group.plans)==0||
        len(group.plans)!=len(group.measured){return result,errors.New("C1 bulk SQL: invalid measured group")}
    plans:=group.plans
    for _,m:=range group.measured{if m.sqlNative{if err=localBulkCatalogMatches(w.types);err!=nil{return result,err};break}}
    first:=plans[0]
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
    }
    transactionStart:=time.Now()
    tx,err:=w.conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted})
    if err!=nil{return result,err}
    defer tx.Rollback(context.Background())
    began:=time.Now()
    if err=lockBulkOriginals(ctx,tx,plans);err!=nil{return result,err}
    states,segmentPresent,err:=inspectBulkOriginals(ctx,tx,plans);if err!=nil{return result,err}
    fresh:=make([]sensorsor.BatchSQL,0,len(plans))
    measured:=make([]localBulkMeasured,0,len(plans))
    for i,b:=range plans{
        switch states[i]{
        case SQLComplete:result.ReplayedBatches++;result.ReplayedRecords+=int64(b.Evidence.Count)
        case SQLNew:fresh=append(fresh,b);measured=append(measured,group.measured[i])
        default:return result,fmt.Errorf("C1 bulk SQL: refuse %s original %s",states[i],b.BatchUUID)
        }
    }
    result.InspectTime=time.Since(began)
    began=time.Now()
    if len(fresh)>0{
        // Inspection already proved exact immutable segment identity in
        // this transaction. Only a missing segment needs registration.
        if !segmentPresent{if err=registerBulkSegment(ctx,tx,fresh[0]);err!=nil{return result,err}}
        if err=registerBulkBatches(ctx,tx,fresh);err!=nil{return result,err}
    }
    result.MetadataTime=time.Since(began)
    result.CopyTables=make(map[string]localBulkTableMetrics)
    cache:=make(localValueCache)
    for _,name:=range localOrder(w.relational){
        oids:=w.types[name]
        vals:=make([]any,len(oids))
        err=localBulkMeasuredCopyUnits(measured,name,func(unit localBulkCopyUnit)error{
            spanIndex,offset:=0,0
            began:=time.Now()
            n,e:=tx.CopyFrom(ctx,pgx.Identifier{"pathfinder",name},localSchema(w.relational)[name],pgx.CopyFromSlice(unit.rows,func(i int)([]any,error){
                if spanIndex>=len(unit.spans){return nil,errors.New("C1 bulk SQL: exhausted COPY spans")}
                span:=unit.spans[spanIndex]
                index:=span.start+offset
                table:=span.table
                if table.NativeRows!=nil{
                    row:=table.NativeRows[index]
                    if len(row)!=len(oids){return nil,errors.New("C1 bulk SQL: invalid native row width")}
                    if span.sqlNative{offset++;if span.start+offset==span.end{spanIndex++;offset=0};return row,nil}
                    for j,cell:=range row{v,e:=localNativeCopyValue(cache,oids[j],cell,w.relational);if e!=nil{return nil,e};vals[j]=v}
                }else{
                    row:=table.Rows[index]
                    if len(row)!=len(oids){return nil,errors.New("C1 bulk SQL: invalid legacy row width")}
                    for j,cell:=range row{v,e:=cache.value(oids[j],cell);if e!=nil{return nil,e};vals[j]=v}
                }
                offset++
                if span.start+offset==span.end{spanIndex++;offset=0}
                return vals,nil
            }))
            elapsed:=time.Since(began)
            result.CopyTime+=elapsed
            if e!=nil{return e}
            if n!=int64(unit.rows)||spanIndex!=len(unit.spans){return errors.New("C1 bulk SQL: incomplete COPY unit")}
            result.CopyCalls++;result.EvidenceRows+=n;result.CopyBytes+=int64(unit.bytes)
            m:=result.CopyTables[name];m.Rows+=n;m.Calls++;m.Bytes+=int64(unit.bytes);m.Time+=elapsed;result.CopyTables[name]=m
            return nil
        })
        if err!=nil{return result,err}
    }
    began=time.Now()
    if err=completeBulkBatches(ctx,tx,fresh);err!=nil{return result,err}
    result.CompletionTime=time.Since(began)
    began=time.Now()
    if err=tx.Commit(ctx);err!=nil{return localBulkCommitResult{},fmt.Errorf("C1 bulk SQL: commit uncertain; reconcile every original: %w",err)}
    result.CommitTime=time.Since(began)
    result.TransactionTime=time.Since(transactionStart)
    for _,b:=range fresh{result.NewBatches++;result.NewRecords+=int64(b.Evidence.Count)}
    return result,nil
}
