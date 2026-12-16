package sensorc1

import (
    "context"
    "fmt"

    "github.com/jackc/pgx/v5"
)

// Validate the exact physical column roster and supported types for the named SQL schema.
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
