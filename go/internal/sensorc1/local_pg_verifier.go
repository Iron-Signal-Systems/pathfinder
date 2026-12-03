package sensorc1

// Native read-only B. No psql, no generated VALUES statements, no SQL
// temporary tables, no ingest-side prepared objects. Each worker receives
// plans reconstructed by the independent source reader in the B process.
import (
    "bytes"
    "context"
    "encoding/json"
    "errors"
    "fmt"
    "io"
    "math/big"
    "path/filepath"
    "reflect"
    "strings"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/go/internal/sensorsor"
    "github.com/jackc/pgx/v5"
    "github.com/jackc/pgx/v5/pgtype"
)

type LocalPGVerifier struct {
    conn *pgx.Conn
    role string
    types map[string][]uint32
}

func OpenLocalPGVerifier(ctx context.Context,socket,role string)(*LocalPGVerifier,error){
    if ctx==nil||!localSocketPath.MatchString(socket)||filepath.Clean(socket)!=socket||!localSQLRole.MatchString(role){
        return nil,errors.New("C1 local B: explicit Unix socket and read-only role required")
    }
    cfg,err:=pgx.ParseConfig("host="+socket+" port=5432 user="+role+" dbname="+CloneDatabase+" sslmode=disable connect_timeout=6")
    if err!=nil{return nil,err}
    cfg.Host=socket;cfg.Port=5432;cfg.User=role;cfg.Database=CloneDatabase
    cfg.Password="";cfg.TLSConfig=nil;cfg.Fallbacks=nil
    cfg.RuntimeParams=map[string]string{"application_name":"pathfinder-c1-local-b",
        "standard_conforming_strings":"on","default_transaction_read_only":"on"}
    c,err:=pgx.ConnectConfig(ctx,cfg)
    if err!=nil{return nil,err}
    v:=&LocalPGVerifier{conn:c,role:role}
    v.types,err=v.catalog(ctx)
    if err!=nil{_ = c.Close(context.Background());return nil,err}
    return v,nil
}

func(v *LocalPGVerifier)Close(ctx context.Context)error{
    if v==nil||v.conn==nil{return nil}
    return v.conn.Close(ctx)
}

func(v *LocalPGVerifier)catalog(ctx context.Context)(map[string][]uint32,error){
    var db,role string
    var safe bool
    err:=v.conn.QueryRow(ctx,`SELECT current_database(),current_user,
      inet_server_addr() IS NULL
      AND current_setting('default_transaction_read_only')='on'
      AND current_setting('standard_conforming_strings')='on'
      AND NOT (SELECT rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls FROM pg_roles WHERE rolname=current_user)
      AND NOT has_schema_privilege(current_user,'pathfinder','CREATE')
      AND NOT EXISTS(SELECT 1 FROM pg_database WHERE datname='pathfinder'
                     AND has_database_privilege(current_user,oid,'CONNECT'))
      AND NOT EXISTS(
        SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
        WHERE n.nspname='pathfinder' AND c.relkind IN ('r','p','v','m','f')
          AND (has_table_privilege(current_user,c.oid,'INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER')
            OR has_any_column_privilege(current_user,c.oid,'INSERT,UPDATE,REFERENCES'))
      )`).Scan(&db,&role,&safe)
    if err!=nil{return nil,err}
    if db!=CloneDatabase||role!=v.role||!safe{return nil,errors.New("C1 local B: unsafe clone or verifier privileges")}
    for _,name:=range append([]string{"sensor","sensor_segment","sensor_batch","sensor_batch_index_completion"},localCopyOrder...){
        var canRead bool
        if err=v.conn.QueryRow(ctx,"SELECT has_table_privilege(current_user,$1,'SELECT')","pathfinder."+name).Scan(&canRead);err!=nil{return nil,err}
        if !canRead{return nil,fmt.Errorf("C1 local B: SELECT denied for %s",name)}
    }
    types:=map[string][]uint32{}
    for _,name:=range localCopyOrder{
        rows,err:=v.conn.Query(ctx,`SELECT a.attname,a.atttypid
           FROM pg_attribute a JOIN pg_class c ON c.oid=a.attrelid
           JOIN pg_namespace n ON n.oid=c.relnamespace
           WHERE n.nspname='pathfinder' AND c.relname=$1 AND a.attnum>0 AND NOT a.attisdropped`,name)
        if err!=nil{return nil,err}
        cols:=map[string]uint32{}
        for rows.Next(){
            var col string;var oid uint32
            if err:=rows.Scan(&col,&oid);err!=nil{rows.Close();return nil,err}
            cols[col]=oid
        }
        err=rows.Err();rows.Close();if err!=nil{return nil,err}
        for _,col:=range sensorsor.Schema[name]{
            oid:=cols[col]
            if !localSupportedType(oid){return nil,fmt.Errorf("C1 local B: unexpected catalog %s.%s type %d",name,col,oid)}
            types[name]=append(types[name],oid)
        }
    }
    return types,nil
}

func(v *LocalPGVerifier)VerifyFinalCatalog(ctx context.Context)error{
    types,err:=v.catalog(ctx);if err!=nil{return err}
    if !reflect.DeepEqual(types,v.types){return errors.New("C1 local B: SQL catalog changed during verification")}
    return nil
}

// Exact PostgreSQL jsonb semantics: object key order and whitespace are
// immaterial, array order matters, and equal decimal numbers compare equal.
// The server validates the stored JSONB; use arbitrary precision rather
// than converting evidence numbers to float64.
func localJSONEqual(a,b []byte)(bool,error){
    if bytes.Equal(a,b){return true,nil}
    decode:=func(raw []byte)(any,error){
        d:=json.NewDecoder(bytes.NewReader(raw));d.UseNumber()
        var x any
        if err:=d.Decode(&x);err!=nil{return nil,err}
        var extra any
        if err:=d.Decode(&extra);err!=io.EOF{return nil,errors.New("C1 local B: trailing JSON value")}
        return x,nil
    }
    x,err:=decode(a);if err!=nil{return false,err}
    y,err:=decode(b);if err!=nil{return false,err}
    return localJSONValueEqual(x,y),nil
}
func localJSONValueEqual(a,b any)bool{
    switch x:=a.(type){
    case json.Number:
        y,ok:=b.(json.Number);if !ok{return false}
        if x==y{return true}
        l,ok:=new(big.Rat).SetString(string(x));if !ok{return false}
        r,ok:=new(big.Rat).SetString(string(y));return ok&&l.Cmp(r)==0
    case []any:
        y,ok:=b.([]any);if !ok||len(x)!=len(y){return false}
        for i:=range x{if !localJSONValueEqual(x[i],y[i]){return false}}
        return true
    case map[string]any:
        y,ok:=b.(map[string]any);if !ok||len(x)!=len(y){return false}
        for k,v:=range x{w,ok:=y[k];if !ok||!localJSONValueEqual(v,w){return false}}
        return true
    default:return reflect.DeepEqual(a,b)
    }
}

// Order by source ordinal rather than database insertion order. Child
// ordering reproduces the projector's parent, section and child ordinals.
func localBQuery(name string)(string,error){
    table,ok:=sqlReadback[name];if !ok{return "",errors.New("C1 local B: unsupported table")}
    cols:=sensorsor.Schema[name]
    selectCols:=make([]string,len(cols))
    for i,c:=range cols{selectCols[i]="d."+c}
    where,order:="d.batch_id","d.record_ordinal"
    switch name{
    case "sensor_dns_question":where="o.batch_id";order="o.record_ordinal,d.question_ordinal"
    case "sensor_dns_record":where="o.batch_id";order="o.record_ordinal,CASE d.section WHEN 'answer' THEN 0 WHEN 'authority' THEN 1 WHEN 'additional' THEN 2 ELSE 3 END,d.record_ordinal"
    case "sensor_identity_endpoint":where="o.batch_id";order="o.record_ordinal,d.endpoint_ordinal"
    }
    return "SELECT "+strings.Join(selectCols,",")+" FROM pathfinder."+name+" d "+table.join+
        " WHERE "+where+"=$1::text::uuid ORDER BY "+order,nil
}

func(v *LocalPGVerifier)verifyTable(ctx context.Context,tx pgx.Tx,b sensorsor.BatchSQL,name string)error{
    table:=b.Evidence.Tables[name]
    if table!=nil{
        if !sameReadbackSchema(table,name){return errors.New("C1 local B: invalid original column roster")}
        if b.Evidence.IsNative()!=(table.NativeRows!=nil)||(table.NativeRows!=nil&&len(table.Rows)!=0){return errors.New("C1 local B: mixed native and historical projection")}
    }
    expectedCount:=table.RowCount()
    q,err:=localBQuery(name);if err!=nil{return err}
    rows,err:=tx.Query(ctx,q,pgx.QueryResultFormats{pgtype.BinaryFormatCode},b.BatchUUID)
    if err!=nil{return err}
    defer rows.Close()
    oids:=v.types[name]
    fields:=rows.FieldDescriptions()
    if len(fields)!=len(oids){return errors.New("C1 local B: SQL column count drift")}
    for j,f:=range fields{
        if f.DataTypeOID!=oids[j]||f.Format!=pgtype.BinaryFormatCode||f.Name!=sensorsor.Schema[name][j]{
            return errors.New("C1 local B: SQL field type or format drift")
        }
    }
    i:=0
    scratch:=make([]byte,0,4096)
    cache:=make(localValueCache)
    for rows.Next(){
        if i>=expectedCount{return fmt.Errorf("C1 local B: extra %s row",name)}
        actual:=rows.RawValues()
        var native []any
        var legacy []string
        width:=0
        if table.NativeRows!=nil{native=table.NativeRows[i];width=len(native)}else{legacy=table.Rows[i];width=len(legacy)}
        if width!=len(oids)||len(actual)!=len(oids){return errors.New("C1 local B: row width drift")}
        for j,oid:=range oids{
            var val any
            var err error
            if native!=nil{val,err=localNativeCopyValue(cache,oid,native[j])}else{val,err=cache.value(oid,legacy[j])}
            if err!=nil{return err}
            if val==nil{
                if actual[j]!=nil{return fmt.Errorf("C1 local B: %s row %d unexpected nonnull %s",name,i+1,fields[j].Name)}
                continue
            }
            if actual[j]==nil{return fmt.Errorf("C1 local B: %s row %d unexpected null %s",name,i+1,fields[j].Name)}
            encoded,err:=v.conn.TypeMap().Encode(oid,pgtype.BinaryFormatCode,val,scratch[:0])
            if err!=nil{return err}
            equal:=bytes.Equal(encoded,actual[j])
            if !equal&&oid==pgtype.JSONBOID{
                if len(encoded)<1||len(actual[j])<1||encoded[0]!=1||actual[j][0]!=1{return errors.New("C1 local B: invalid JSONB binary version")}
                equal,err=localJSONEqual(encoded[1:],actual[j][1:]);if err!=nil{return err}
            }
            scratch=encoded[:0]
            if !equal{return fmt.Errorf("C1 local B: %s row %d mismatch %s",name,i+1,fields[j].Name)}
        }
        i++
    }
    if err=rows.Err();err!=nil{return err}
    if i!=expectedCount{return fmt.Errorf("C1 local B: %s row count %d/%d",name,i,expectedCount)}
    return nil
}

// VerifyCommitted waits only for the exact original batch. Once visible,
// metadata and all typed rows are compared within one repeatable-read
// read-only snapshot. No cache of SQL evidence or prior completion exists.
func(v *LocalPGVerifier)VerifyCommitted(ctx context.Context,b sensorsor.BatchSQL,poll,maxWait time.Duration)error{
    if v==nil||v.conn==nil||ctx==nil||poll<=0||maxWait<poll{return errors.New("C1 local B: invalid verification configuration")}
    if err:=b.Validate();err!=nil{return err}
    base,err:=readbackBase(b.Stream);if err!=nil{return err}
    if parent:=b.Evidence.Tables[base];parent==nil||parent.RowCount()!=b.Evidence.Count{return errors.New("C1 local B: missing original parent rows")}
    names:=[]string{base}
    if base=="sensor_observation"{names=append(names,"sensor_dns_question","sensor_dns_record")}
    if base=="sensor_identity_snapshot"{names=append(names,"sensor_identity_endpoint")}
    ctx,cancel:=context.WithTimeout(ctx,maxWait);defer cancel()
    for{
        complete,err:=v.verifySnapshot(ctx,b,names)
        if err!=nil{return err}
        if complete{return nil}
        timer:=time.NewTimer(poll)
        select{case <-ctx.Done():timer.Stop();return ctx.Err();case <-timer.C:}
    }
}
func(v *LocalPGVerifier)verifySnapshot(ctx context.Context,b sensorsor.BatchSQL,names []string)(bool,error){
    tx,err:=v.conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.RepeatableRead,AccessMode:pgx.ReadOnly})
    if err!=nil{return false,err}
    defer tx.Rollback(context.Background())
    var state string
    if err=tx.QueryRow(ctx,pgInspectQuery(b)).Scan(&state);err!=nil{return false,err}
    switch SQLBatchState(state){
    case SQLNew:return false,nil
    case SQLComplete:
        for _,name:=range names{if err=v.verifyTable(ctx,tx,b,name);err!=nil{return false,err}}
        return true,tx.Commit(ctx)
    default:return false,fmt.Errorf("C1 local B: refuse %s batch state",state)
    }
}
