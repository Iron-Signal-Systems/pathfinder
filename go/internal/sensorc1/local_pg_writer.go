package sensorc1

// Native one-jail C1 writer. A worker owns one persistent local PostgreSQL
// connection. The old psql/JSON handoff implementation is not used here.
import (
    "context"
    "encoding/json"
    "errors"
    "fmt"
    "net"
    "net/netip"
    "path/filepath"
    "regexp"
    "strconv"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/go/internal/sensorsor"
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
}

type LocalCommitResult struct {
    AlreadyCommitted bool
    SourceRows, EvidenceRows, CopyCalls int64
    InspectTime, CopyTime, CommitTime time.Duration
}

// OpenLocalPGWriter uses only a local Unix socket and explicit clone-only
// authorization. Native peer authentication is expected; no password or
// TCP fallback is permitted. Each worker exclusively owns its connection.
func OpenLocalPGWriter(ctx context.Context,socket,role,authorization string)(*LocalPGWriter,error){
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
    w:=&LocalPGWriter{conn:conn,types:map[string][]uint32{}}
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
    tables:=append([]string{"sensor_segment","sensor_batch","sensor_batch_index_completion"},localCopyOrder...)
    for _,table:=range tables{
        var allowed bool
        err=w.conn.QueryRow(ctx,`SELECT
           has_table_privilege(current_user,$1,'SELECT') AND
           has_table_privilege(current_user,$1,'INSERT') AND
           NOT has_table_privilege(current_user,$1,'UPDATE,DELETE,TRUNCATE,TRIGGER,REFERENCES') AND
           NOT has_any_column_privilege(current_user,$1,'UPDATE,REFERENCES')`,
           "pathfinder."+table).Scan(&allowed)
        if err!=nil{return err}
        if !allowed{return fmt.Errorf("C1 local SQL: unsafe append-only privileges for %s",table)}
    }
    for _,table:=range localCopyOrder{
        rows,err:=w.conn.Query(ctx,`
            SELECT a.attname,a.atttypid FROM pg_attribute a
            JOIN pg_class c ON c.oid=a.attrelid
            JOIN pg_namespace n ON n.oid=c.relnamespace
            WHERE n.nspname='pathfinder' AND c.relname=$1
              AND a.attnum>0 AND NOT a.attisdropped`,table)
        if err!=nil{return err}
        catalog:=map[string]uint32{}
        for rows.Next(){
            var name string
            var oid uint32
            if err:=rows.Scan(&name,&oid);err!=nil{rows.Close();return err}
            catalog[name]=oid
        }
        err=rows.Err()
        rows.Close()
        if err!=nil{return err}
        for _,name:=range sensorsor.Schema[table]{
            oid:=catalog[name]
            if !localSupportedType(oid){return fmt.Errorf("C1 local SQL: unsupported %s.%s type %d",table,name,oid)}
            w.types[table]=append(w.types[table],oid)
        }
    }
    return nil
}

func localSupportedType(oid uint32)bool{
    switch oid{
    case pgtype.TextOID,pgtype.VarcharOID,pgtype.BPCharOID,
        pgtype.Int4OID,pgtype.Int8OID,pgtype.BoolOID,pgtype.UUIDOID,
        pgtype.TimestamptzOID,pgtype.InetOID,pgtype.MacaddrOID,pgtype.JSONBOID:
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

// Commit accepts an in-process plan from the trusted local source reader.
// It never calls Prepare/ValidatePrepared, renders CSV, spawns psql, or
// transfers work between jails. Metadata, parent/children, and completion
// remain atomic per original batch. SQL completion is NOT B acceptance.
func(w *LocalPGWriter)Commit(ctx context.Context,b sensorsor.BatchSQL)(result LocalCommitResult,err error){
    if w==nil||w.conn==nil||ctx==nil{return result,errors.New("C1 local SQL: missing worker")}
    if err=b.Validate();err!=nil{return result,err}
    base,err:=readbackBase(b.Stream);if err!=nil{return result,err}
    for name,table:=range b.Evidence.Tables{
        allowed:=name==base || (base=="sensor_observation"&&(name=="sensor_dns_question"||name=="sensor_dns_record")) ||
            (base=="sensor_identity_snapshot"&&name=="sensor_identity_endpoint")
        if !allowed||table==nil||table.Table!=name||len(table.Names)!=len(w.types[name]){
            return result,fmt.Errorf("C1 local SQL: invalid projection table %s",name)
        }
        for i,col:=range sensorsor.Schema[name]{if table.Names[i]!=col{return result,errors.New("C1 local SQL: column order changed")}}
    }
    parent:=b.Evidence.Tables[base]
    if parent==nil||len(parent.Rows)!=b.Evidence.Count{return result,errors.New("C1 local SQL: incomplete parent projection")}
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
    if _,err=tx.Exec(ctx,`INSERT INTO pathfinder.sensor_segment
       (segment_id,sensor_id,stream,source_filename,stored_sha256,stored_bytes,record_count,custody_reference)
       VALUES ($1::text::uuid,$2::text::uuid,$3,$4,$5,$6,$7,$8)
       ON CONFLICT (sensor_id,stream,stored_sha256) DO NOTHING`,
       b.SegmentUUID,b.SensorUUID,b.Stream,b.SegmentFilename,b.SegmentSHA,b.SegmentBytes,b.SegmentRecords,b.SegmentReference);err!=nil{return result,err}
    // A concurrent segment registration may have occurred after inspection.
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
    for _,name:=range localCopyOrder{
        table:=b.Evidence.Tables[name]
        if table==nil{continue}
        oids:=w.types[name]
        for start:=0;start<len(table.Rows);start+=localCopyMaxRows{
            end:=start+localCopyMaxRows;if end>len(table.Rows){end=len(table.Rows)}
            chunk:=table.Rows[start:end]
            copyStart:=time.Now()
            n,e:=tx.CopyFrom(ctx,pgx.Identifier{"pathfinder",name},table.Names,
                pgx.CopyFromSlice(len(chunk),func(i int)([]any,error){
                    row:=chunk[i]
                    if len(row)!=len(oids){return nil,errors.New("invalid projected row width")}
                    vals:=make([]any,len(row))
                    for j,s:=range row{
                        v,e:=cache.value(oids[j],s)
                        if e!=nil{return nil,fmt.Errorf("%s.%s: %w",name,table.Names[j],e)}
                        vals[j]=v
                    }
                    return vals,nil
                }))
            result.CopyTime+=time.Since(copyStart)
            if e!=nil{return result,e}
            if n!=int64(len(chunk)){return result,errors.New("C1 local SQL: short binary COPY")}
            result.CopyCalls++
            result.EvidenceRows+=n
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
