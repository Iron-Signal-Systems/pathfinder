package sensorc1

// Predecessor read-only direct-table SQL verifier (regression only).
import (
    "context"
    "errors"
    "fmt"
    "path/filepath"
    "reflect"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
    "github.com/jackc/pgx/v5"
    "github.com/jackc/pgx/v5/pgtype"
)

type LocalPGVerifier struct {
    conn *pgx.Conn
    role string
    types map[string][]uint32
    relational bool
}

func OpenLocalPGVerifier(ctx context.Context,socket,role string,relational ...bool)(*LocalPGVerifier,error){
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
    v:=&LocalPGVerifier{conn:c,role:role,relational:len(relational)==1&&relational[0]}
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
    tables:=append([]string{"sensor","sensor_segment","sensor_batch","sensor_batch_index_completion"},localOrder(v.relational)...)
    if err=localCatalogPrivileges(ctx,v.conn,tables,false);err!=nil{return nil,err}
    return localCatalogTypes(ctx,v.conn,v.relational)
}

func(v *LocalPGVerifier)VerifyFinalCatalog(ctx context.Context)error{
    types,err:=v.catalog(ctx);if err!=nil{return err}
    if !reflect.DeepEqual(types,v.types){return errors.New("C1 local B: SQL catalog changed during verification")}
    return nil
}

func(v *LocalPGVerifier)verifyTable(ctx context.Context,tx pgx.Tx,b sensorsor.BatchSQL,name string)error{
    table:=b.Evidence.Tables[name]
    if table!=nil{
        if !localSameSchema(table,name,v.relational){return errors.New("C1 local B: invalid original column roster")}
        if b.Evidence.IsNative()!=(table.NativeRows!=nil)||(table.NativeRows!=nil&&len(table.Rows)!=0){return errors.New("C1 local B: mixed native and historical projection")}
    }
    expectedCount:=table.RowCount()
    q,err:=localBQuery(name,v.relational);if err!=nil{return err}
    rows,err:=tx.Query(ctx,q,pgx.QueryResultFormats{pgtype.BinaryFormatCode},b.BatchUUID)
    if err!=nil{return err}
    defer rows.Close()
    return v.compareTableRows(rows,table,name,expectedCount)
}

// Both full-table readback and bounded cursor fetch compare the exact
// PostgreSQL binary column contract and every expected cell.
func(v *LocalPGVerifier)compareTableRows(rows pgx.Rows,table *sensorsor.Columns,name string,expectedCount int)error{
    return v.compareTableRowsWithContract(rows,table,name,expectedCount,v.types[name],localSchema(v.relational)[name])
}
func(v *LocalPGVerifier)compareTableRowsWithContract(rows pgx.Rows,table *sensorsor.Columns,name string,expectedCount int,oids []uint32,columns []string)error{
    return compareLocalTableRowsWithContract(v.conn,v.relational,rows,table,name,expectedCount,oids,columns)
}

// VerifyCommitted waits only for the exact original batch. Once visible,
// metadata and all typed rows are compared within one repeatable-read
// read-only snapshot. No cache of SQL evidence or prior completion exists.
func(v *LocalPGVerifier)VerifyCommitted(ctx context.Context,b sensorsor.BatchSQL,poll,maxWait time.Duration)error{
    if v==nil||v.conn==nil||ctx==nil||poll<=0||maxWait<poll{return errors.New("C1 local B: invalid verification configuration")}
    if err:=b.Validate();err!=nil{return err}
    base,err:=readbackBase(b.Stream);if err!=nil{return err}
    if parent:=b.Evidence.Tables[base];parent==nil||parent.RowCount()!=b.Evidence.Count{return errors.New("C1 local B: missing original parent rows")}
    if b.Evidence.IsRelational()!=v.relational{return errors.New("C1 local B: projection mode mismatch")}
    names:=localFamilyTables(base,v.relational)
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
