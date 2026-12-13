package sensorc1

// Native one-jail C1 writer. A worker owns one persistent local PostgreSQL
// connection. The old psql/JSON handoff implementation is not used here.
import (
    "context"
    "encoding/json"
    "errors"
    "fmt"
    "math"
    "math/big"
    "net"
    "net/netip"
    "path/filepath"
    "regexp"
    "strconv"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
    "github.com/jackc/pgx/v5"
    "github.com/jackc/pgx/v5/pgtype"
)

const localCopyMaxRows = 4096

var localSocketPath = regexp.MustCompile("^/[A-Za-z0-9_./-]+$")
var localSQLRole = regexp.MustCompile("^[A-Za-z_][A-Za-z0-9_-]*$")

var localCopyOrder = []string{
    "sensor_observation", "sensor_dns_question", "sensor_dns_record",
    "sensor_conntrack_event", "sensor_identity_snapshot", "sensor_identity_endpoint",
    "sensor_health",
}

type LocalPGWriter struct {
    conn *pgx.Conn
    types map[string][]uint32
    relational bool
}

type LocalCommitResult struct {
    AlreadyCommitted bool
    SourceRows, EvidenceRows, CopyCalls int64
    InspectTime, CopyTime, CommitTime time.Duration
}

// OpenLocalPGWriter uses only a local Unix socket and explicit clone-only
// authorization. Native peer authentication is expected; no password or
// TCP fallback is permitted. Each worker exclusively owns its connection.
func OpenLocalPGWriter(ctx context.Context,socket,role,authorization string,relational ...bool)(*LocalPGWriter,error){
    if ctx==nil || authorization!=CloneWriteAuthorization ||
        !localSocketPath.MatchString(socket) || filepath.Clean(socket)!=socket ||
        !localSQLRole.MatchString(role) {
        return nil,errors.New("C1 local SQL: explicit isolated clone approval, local socket and role required")
    }
    cfg,err:=pgx.ParseConfig("host="+socket+" port=5432 user="+role+
        " dbname="+CloneDatabase+" sslmode=disable connect_timeout=6")
    if err!=nil{return nil,err}
    cfg.Host=socket
    cfg.Port=5432
    cfg.User=role
    cfg.Database=CloneDatabase
    cfg.Password=""
    cfg.TLSConfig=nil
    cfg.Fallbacks=nil
    cfg.RuntimeParams=map[string]string{
        "application_name":"pathfinder-c1-local-writer",
        "standard_conforming_strings":"on",
        "synchronous_commit":"on",
    }
    conn,err:=pgx.ConnectConfig(ctx,cfg)
    if err!=nil{return nil,err}
    w:=&LocalPGWriter{conn:conn,types:map[string][]uint32{},relational:len(relational)==1&&relational[0]}
    if err=w.preflight(ctx,role);err!=nil{
        _=conn.Close(context.Background())
        return nil,err
    }
    return w,nil
}

func(w *LocalPGWriter)Close(ctx context.Context)error{
    if w==nil||w.conn==nil{return nil}
    return w.conn.Close(ctx)
}

func(w *LocalPGWriter)preflight(ctx context.Context,role string)error{
    var db,user string
    var safe bool
    err:=w.conn.QueryRow(ctx,`
        SELECT current_database(),current_user,
          inet_server_addr() IS NULL
          AND NOT (SELECT rolsuper OR rolcreatedb OR rolcreaterole
                   FROM pg_roles WHERE rolname=current_user)
          AND NOT has_schema_privilege(current_user,'pathfinder','CREATE')
          AND NOT EXISTS(SELECT 1 FROM pg_database WHERE datname='pathfinder'
                         AND has_database_privilege(current_user,oid,'CONNECT'))
          AND current_setting('synchronous_commit')='on'
          AND current_setting('standard_conforming_strings')='on'
          AND current_setting('default_transaction_read_only')='off'
    `).Scan(&db,&user,&safe)
    if err!=nil{return err}
    if db!=CloneDatabase||user!=role||!safe{return errors.New("C1 local SQL: unsafe clone/role/session")}
    tables:=append([]string{"sensor_segment","sensor_batch","sensor_batch_index_completion"},localOrder(w.relational)...)
    if err=localCatalogPrivileges(ctx,w.conn,tables,true);err!=nil{return err}
    w.types,err=localCatalogTypes(ctx,w.conn,w.relational)
    if err!=nil{return err}
    return nil
}

func localSupportedType(oid uint32)bool{
    switch oid{
    case pgtype.TextOID,pgtype.VarcharOID,pgtype.BPCharOID,
        pgtype.Int4OID,pgtype.Int8OID,pgtype.BoolOID,pgtype.UUIDOID,
        pgtype.TimestamptzOID,pgtype.InetOID,pgtype.MacaddrOID,pgtype.JSONBOID,pgtype.TextArrayOID,pgtype.NumericOID,pgtype.ByteaOID,pgtype.ByteaArrayOID,pgtype.InetArrayOID,pgtype.Int4ArrayOID:
        return true
    }
    return false
}

// PostgreSQL text timestamp input rounds to microseconds. Preserve the
// historical text COPY representation rather than truncating ns on binary
// encoding. Original nanosecond timestamps remain in observed_at_ns.
func localPGTime(t time.Time)time.Time{
    ns:=t.Nanosecond()
    us:=ns/1000
    rem:=ns%1000
    if rem>500 || (rem==500 && us%2!=0){us++}
    return time.Unix(t.Unix(),int64(us)*1000).UTC()
}

func localCopyValue(oid uint32,s string)(any,error){
    if s=="\\N"{return nil,nil}
    switch oid{
    case pgtype.TextOID,pgtype.VarcharOID,pgtype.BPCharOID:
        return s,nil
    case pgtype.Int4OID:
        n,err:=strconv.ParseInt(s,10,32);return int32(n),err
    case pgtype.Int8OID:
        return strconv.ParseInt(s,10,64)
    case pgtype.BoolOID:
        return strconv.ParseBool(s)
    case pgtype.UUIDOID:
        var u pgtype.UUID
        err:=u.Scan(s);return u,err
    case pgtype.TimestamptzOID:
        t,err:=time.Parse(time.RFC3339Nano,s);return localPGTime(t),err
    case pgtype.InetOID:
        return netip.ParseAddr(s)
    case pgtype.MacaddrOID:
        mac,err:=net.ParseMAC(s)
        if err==nil&&len(mac)!=6{return nil,errors.New("invalid macaddr length")}
        return mac,err
    case pgtype.JSONBOID:
        // Projection has already parsed the JSON. PostgreSQL still validates
        // JSONB when decoding the binary COPY payload.
        return json.RawMessage(s),nil
    default:return nil,fmt.Errorf("unsupported PostgreSQL COPY type %d",oid)
    }
}

// Bound conversion reuse to one original batch. Sensor/batch UUIDs and
// common network endpoints recur in thousands of rows. Do not cache
// unique JSON, ordinals or unbounded source data.
type localValueKey struct { oid uint32; value string }
type localValueCache map[localValueKey]any
func(c localValueCache) value(oid uint32,s string)(any,error){
    switch oid {
    case pgtype.UUIDOID,pgtype.InetOID,pgtype.MacaddrOID:
        key:=localValueKey{oid,s}
        if v,ok:=c[key];ok{return v,nil}
        v,err:=localCopyValue(oid,s)
        if err==nil&&len(c)<512{c[key]=v}
        return v,err
    default:return localCopyValue(oid,s)
    }
}

// Native cells never pass through decimal/time/address strings. Keep the
// historical NULL sentinel and exact integer bounds used by text COPY.
// A catalog/type mismatch must fail closed, not fall back to coercion.
func localNativeCopyValue(cache localValueCache,oid uint32,v any,relational ...bool)(any,error){
    switch x:=v.(type){
    case nil:return nil,nil
    case string:
        if len(relational)==1&&relational[0]{
            switch oid{case pgtype.TextOID,pgtype.VarcharOID,pgtype.BPCharOID:return x,nil}
        }
        return cache.value(oid,x)
    case bool:
        if oid==pgtype.BoolOID{return x,nil}
    case int:
        return localNativeCopyValue(cache,oid,int64(x))
    case int64:
        if oid==pgtype.Int8OID{return x,nil}
        if oid==pgtype.Int4OID&&x>=math.MinInt32&&x<=math.MaxInt32{return int32(x),nil}
    case uint64:
        if oid==pgtype.NumericOID{return pgtype.Numeric{Int:new(big.Int).SetUint64(x),Valid:true},nil}
        if x<=math.MaxInt64{return localNativeCopyValue(cache,oid,int64(x))}
    case []byte:
        if oid==pgtype.ByteaOID{if x==nil{return nil,nil};return x,nil}
    case [][]byte:
        if oid==pgtype.ByteaArrayOID{if x==nil{return nil,nil};return x,nil}
    case []netip.Addr:
        if oid==pgtype.InetArrayOID{if x==nil{return nil,nil};return x,nil}
    case []int32:
        if oid==pgtype.Int4ArrayOID{if x==nil{return nil,nil};return x,nil}
    case []string:
        if oid==pgtype.TextArrayOID{if x==nil{return nil,nil};return x,nil}
    case time.Time:
        if oid==pgtype.TimestamptzOID{return localPGTime(x),nil}
    case netip.Addr:
        if oid==pgtype.InetOID&&x.IsValid(){return x,nil}
    case net.HardwareAddr:
        if oid==pgtype.MacaddrOID&&len(x)==6{return x,nil}
    case json.RawMessage:
        if oid==pgtype.JSONBOID{return x,nil}
    }
    return nil,fmt.Errorf("invalid native projected value %T for PostgreSQL type %d",v,oid)
}

// Bound COPY by BOTH row count and conservative encoded byte estimate,
// independently of original batch count. Include field lengths and binary
// framing. No second large buffer or materialization is needed.
const localCopyMaxBytes = 16 << 20
func localCopyRowBytes(table *sensorsor.Columns,i int)int{
    n:=2+4*len(table.Names)
    if table.NativeRows!=nil{
        for _,v:=range table.NativeRows[i]{
            switch x:=v.(type){
            case nil:
            case string:n+=len(x)+32
            case json.RawMessage:n+=len(x)+1
            case []string: n+=32;for _,s:=range x{n+=len(s)+4}
            case []byte:n+=len(x)+32
            case [][]byte:n+=32;for _,b:=range x{n+=len(b)+4}
            case []netip.Addr:n+=32+32*len(x)
            case []int32:n+=32+8*len(x)
            default:n+=32
            }
        }
    }else{
        for _,s:=range table.Rows[i]{n+=len(s)+32}
    }
    return n
}
func localCopyChunkEnd(table *sensorsor.Columns,start int)(int,int,error){
    return localCopyChunkEndBounded(table,start,localCopyMaxRows,localCopyMaxBytes)
}
func localCopyChunkEndBounded(table *sensorsor.Columns,start,maxRows,maxBytes int)(int,int,error){
    end,total:=start,0
    for end<table.RowCount()&&end-start<maxRows{
        n:=localCopyRowBytes(table,end)
        if n>maxBytes{return 0,0,errors.New("C1 local SQL: projected row exceeds COPY byte limit")}
        if total+n>maxBytes{break}
        total+=n;end++
    }
    return end,total,nil
}

// Commit accepts an in-process plan from the trusted local source reader.
// It never calls Prepare/ValidatePrepared, renders CSV, spawns psql, or
// transfers work between jails. Metadata, parent/children, and completion
// remain atomic per original batch. SQL completion is NOT B acceptance.
func(w *LocalPGWriter)Commit(ctx context.Context,b sensorsor.BatchSQL)(result LocalCommitResult,err error){
    if w==nil||w.conn==nil||ctx==nil{return result,errors.New("C1 local SQL: missing worker")}
    if err=b.Validate();err!=nil{return result,err}
    base,err:=readbackBase(b.Stream);if err!=nil{return result,err}
    if b.Evidence.IsRelational()!=w.relational{return result,errors.New("C1 local SQL: projection mode mismatch")}
    for name,table:=range b.Evidence.Tables{
        allowed:=localAllowedTable(base,name,w.relational)
        if !allowed||table==nil||table.Table!=name||len(table.Names)!=len(w.types[name]){
            return result,fmt.Errorf("C1 local SQL: invalid projection table %s",name)
        }
        if b.Evidence.IsNative()!=(table.NativeRows!=nil)|| (table.NativeRows!=nil&&len(table.Rows)!=0){return result,errors.New("C1 local SQL: mixed native and historical projection")}
        for i,col:=range localSchema(w.relational)[name]{if table.Names[i]!=col{return result,errors.New("C1 local SQL: column order changed")}}
    }
    parent:=b.Evidence.Tables[base]
    if parent==nil||parent.RowCount()!=b.Evidence.Count{return result,errors.New("C1 local SQL: incomplete parent projection")}
    tx,err:=w.conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted})
    if err!=nil{return result,err}
    defer tx.Rollback(context.Background())
    started:=time.Now()
    if _,err=tx.Exec(ctx,"SELECT pg_advisory_xact_lock(hashtextextended($1,0))",
        "sensor-index-v1:"+b.SensorUUID+":"+b.Stream+":"+b.WireBatchID);err!=nil{return result,err}
    var state string
    if err=tx.QueryRow(ctx,pgInspectQuery(b)).Scan(&state);err!=nil{return result,err}
    result.InspectTime=time.Since(started)
    switch SQLBatchState(state){
    case SQLComplete:
        result.AlreadyCommitted=true
        result.SourceRows=int64(b.Evidence.Count)
        if err=tx.Commit(ctx);err!=nil{return LocalCommitResult{},err}
        return result,nil
    case SQLNew:
    default:return result,fmt.Errorf("C1 local SQL: refuse partial/conflicting original batch: %s",state)
    }
    // Concurrent original batches may register the same immutable segment.
    // PostgreSQL has BOTH a primary UUID and a natural source/hash key.
    // Targetless DO NOTHING handles either unique-index race; the following
    // exact metadata comparison is mandatory and rejects genuine conflicts.
    if _,err=tx.Exec(ctx,`INSERT INTO pathfinder.sensor_segment
       (segment_id,sensor_id,stream,source_filename,stored_sha256,stored_bytes,record_count,custody_reference)
       VALUES ($1::text::uuid,$2::text::uuid,$3,$4,$5,$6,$7,$8)
       ON CONFLICT DO NOTHING`,
       b.SegmentUUID,b.SensorUUID,b.Stream,b.SegmentFilename,b.SegmentSHA,b.SegmentBytes,b.SegmentRecords,b.SegmentReference);err!=nil{return result,err}
    // A fresh READ COMMITTED statement sees a concurrent winning registration.
    // Never infer equivalence from a skipped insert or suppress a mismatch.
    var segmentOK bool
    if err=tx.QueryRow(ctx,`SELECT EXISTS(SELECT 1 FROM pathfinder.sensor_segment
       WHERE segment_id=$1::text::uuid AND sensor_id=$2::text::uuid AND stream=$3
       AND source_filename=$4 AND stored_sha256=$5 AND stored_bytes=$6
       AND record_count=$7 AND custody_reference=$8)`,
       b.SegmentUUID,b.SensorUUID,b.Stream,b.SegmentFilename,b.SegmentSHA,b.SegmentBytes,b.SegmentRecords,b.SegmentReference).Scan(&segmentOK);err!=nil{return result,err}
    if !segmentOK{return result,errors.New("C1 local SQL: source segment conflict")}
    if _,err=tx.Exec(ctx,`INSERT INTO pathfinder.sensor_batch
       (batch_id,sensor_id,stream,wire_batch_id,schema_version,payload_sha256,payload_bytes,
        record_count,preserved_at,custody_reference,segment_id,first_observed_at,last_observed_at)
       VALUES ($1::text::uuid,$2::text::uuid,$3,$4,$5,$6,$7,$8,$9,$10,$11::text::uuid,$12,$13)`,
       b.BatchUUID,b.SensorUUID,b.Stream,b.WireBatchID,b.SchemaVersion,b.SHA,
       int64(b.Bytes),int64(b.Evidence.Count),localPGTime(b.PreservedAt),b.Reference,b.SegmentUUID,
       localPGTime(b.Evidence.First),localPGTime(b.Evidence.Last));err!=nil{return result,err}
    cache:=make(localValueCache)
    for _,name:=range localOrder(w.relational){
        table:=b.Evidence.Tables[name]
        if table==nil{continue}
        oids:=w.types[name]
        // pgx consumes Values synchronously before asking for the next
        // row. Reuse one bounded row scratch slice per table.
        vals:=make([]any,len(oids))
        for start:=0;start<table.RowCount();{
            end,_,e:=localCopyChunkEnd(table,start)
            if e!=nil{return result,e}
            copyStart:=time.Now()
            n,e:=tx.CopyFrom(ctx,pgx.Identifier{"pathfinder",name},table.Names,
                pgx.CopyFromSlice(end-start,func(i int)([]any,error){
                    index:=start+i
                    if table.NativeRows!=nil{
                        row:=table.NativeRows[index]
                        if len(row)!=len(oids){return nil,errors.New("invalid native projected row width")}
                        for j,cell:=range row{
                            v,e:=localNativeCopyValue(cache,oids[j],cell,w.relational)
                            if e!=nil{return nil,fmt.Errorf("%s.%s: %w",name,table.Names[j],e)}
                            vals[j]=v
                        }
                    }else{
                        row:=table.Rows[index]
                        if len(row)!=len(oids){return nil,errors.New("invalid projected row width")}
                        for j,s:=range row{
                            v,e:=cache.value(oids[j],s)
                            if e!=nil{return nil,fmt.Errorf("%s.%s: %w",name,table.Names[j],e)}
                            vals[j]=v
                        }
                    }
                    return vals,nil
                }))
            result.CopyTime+=time.Since(copyStart)
            if e!=nil{return result,e}
            if n!=int64(end-start){return result,errors.New("C1 local SQL: short binary COPY")}
            result.CopyCalls++
            result.EvidenceRows+=n
            start=end
        }
    }
    if _,err=tx.Exec(ctx,`INSERT INTO pathfinder.sensor_batch_index_completion
       (batch_id,indexed_record_count,indexer_version) VALUES ($1::text::uuid,$2,$3)`,
       b.BatchUUID,int64(b.Evidence.Count),"sensorsor-copy-v1");err!=nil{return result,err}
    commitStart:=time.Now()
    err=tx.Commit(ctx)
    result.CommitTime=time.Since(commitStart)
    if err!=nil{return result,fmt.Errorf("C1 local SQL: commit uncertain; reconcile original identity before replay: %w",err)}
    result.SourceRows=int64(b.Evidence.Count)
    return result,nil
}
