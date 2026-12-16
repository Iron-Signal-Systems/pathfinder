package sensorc1

import (
    "context"
    "fmt"

    "github.com/jackc/pgx/v5"
)

// Batch catalog round trips, not authorization decisions. Every connection
// still performs its own role/session checks and per-table privilege checks.
// Keep the B-wide schema write-privilege exclusion in its existing preflight.
func localCatalogPrivileges(ctx context.Context,conn *pgx.Conn,tables []string,writer bool)error{
    query:=`SELECT t.name,has_table_privilege(current_user,'pathfinder.'||t.name,'SELECT')
        FROM unnest($1::text[]) AS t(name)`
    if writer{
        query=`SELECT t.name,
            has_table_privilege(current_user,'pathfinder.'||t.name,'SELECT') AND
            has_table_privilege(current_user,'pathfinder.'||t.name,'INSERT') AND
            NOT has_table_privilege(current_user,'pathfinder.'||t.name,'UPDATE,DELETE,TRUNCATE,TRIGGER,REFERENCES') AND
            NOT has_any_column_privilege(current_user,'pathfinder.'||t.name,'UPDATE,REFERENCES')
            FROM unnest($1::text[]) AS t(name)`
    }
    rows,err:=conn.Query(ctx,query,tables)
    if err!=nil{return err}
    defer rows.Close()
    checked:=make(map[string]bool,len(tables))
    for rows.Next(){
        var name string
        var allowed bool
        if err=rows.Scan(&name,&allowed);err!=nil{return err}
        if !allowed{return fmt.Errorf("C1 local SQL: required table privileges denied or unsafe for %s",name)}
        checked[name]=true
    }
    if err=rows.Err();err!=nil{return err}
    for _,name:=range tables{
        if !checked[name]{return fmt.Errorf("C1 local SQL: missing privilege proof for %s",name)}
    }
    return nil
}

// Query the same column metadata for all seven COPY/readback relations in
// one statement. Reconstruct the authoritative column order and fail
// closed for missing or unsupported columns, just as per-table reads did.
func localCatalogTypes(ctx context.Context,conn *pgx.Conn,mode ...bool)(map[string][]uint32,error){
    relational:=len(mode)==1&&mode[0]
    return localCatalogTypesFor(ctx,conn,localOrder(relational),localSchema(relational),relational,false)
}

// Candidate callers require the exact physical column roster for their
// new tables, not a permissive subset of the actual catalog.
func localCatalogTypesFor(ctx context.Context,conn *pgx.Conn,order []string,schema map[string][]string,relational,exact bool)(map[string][]uint32,error){
    return localCatalogTypesIn(ctx,conn,order,schema,relational,exact,"pathfinder")
}

