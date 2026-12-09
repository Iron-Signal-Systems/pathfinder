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

func localCatalogTypesIn(ctx context.Context,conn *pgx.Conn,order []string,schema map[string][]string,relational,exact bool,target string)(map[string][]uint32,error){
    if target!="pathfinder"&&target!="pathfinder_a_stage"{return nil,fmt.Errorf("invalid catalog schema")}
    rows,err:=conn.Query(ctx,`
        SELECT c.relname,a.attname,a.atttypid
        FROM pg_attribute a JOIN pg_class c ON c.oid=a.attrelid
        JOIN pg_namespace n ON n.oid=c.relnamespace
        WHERE n.nspname=$2 AND c.relname::text=ANY($1::text[])
          AND a.attnum>0 AND NOT a.attisdropped`,order,target)
    if err!=nil{return nil,err}
    defer rows.Close()
    catalog:=make(map[string]map[string]uint32,len(order))
    for rows.Next(){
        var table,col string
        var oid uint32
        if err=rows.Scan(&table,&col,&oid);err!=nil{return nil,err}
        if catalog[table]==nil{catalog[table]=make(map[string]uint32)}
        catalog[table][col]=oid
    }
    if err=rows.Err();err!=nil{return nil,err}
    types:=make(map[string][]uint32,len(order))
    for _,table:=range order{
        if exact&&len(catalog[table])!=len(schema[table]){return nil,fmt.Errorf("C1 SQL: unexpected column roster for %s",table)}
        if relational {
            for col,oid:=range catalog[table]{
                if col=="raw_record"||col=="raw_endpoint"||oid==114||oid==3802{return nil,fmt.Errorf("C1 relational SQL: forbidden JSON column %s.%s",table,col)}
            }
        }
        for _,col:=range schema[table]{
            oid:=catalog[table][col]
            if !localSupportedType(oid){return nil,fmt.Errorf("C1 local SQL: unsupported %s.%s type %d",table,col,oid)}
            types[table]=append(types[table],oid)
        }
    }
    return types,nil
}
