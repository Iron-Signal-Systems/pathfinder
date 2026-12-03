package sensorc1

import (
    "errors"
    "fmt"

    "github.com/Iron-Signal-Systems/pathfinder/go/internal/sensorsor"
    "github.com/jackc/pgx/v5/pgtype"
)

// Pinned migration-0008 projection OIDs, in sensorsor.Schema order.
// Each SQL worker independently checks its live catalog against this
// contract before it may consume a prepared SQL-native projection.
var localBulkNativeOIDs=map[string][]uint32{
    "sensor_observation": {pgtype.TimestamptzOID,pgtype.UUIDOID,pgtype.UUIDOID,pgtype.UUIDOID,pgtype.Int4OID,pgtype.Int8OID,pgtype.Int8OID,pgtype.TextOID,pgtype.TextOID,pgtype.Int4OID,pgtype.TextOID,pgtype.Int4OID,pgtype.TextOID,pgtype.TextOID,pgtype.TextOID,pgtype.TextOID,pgtype.TextOID,pgtype.InetOID,pgtype.InetOID,pgtype.Int4OID,pgtype.Int4OID,pgtype.MacaddrOID,pgtype.MacaddrOID,pgtype.TextOID,pgtype.Int4OID,pgtype.TextOID,pgtype.TextOID,pgtype.TextOID,pgtype.BoolOID,pgtype.TextOID,pgtype.TextOID,pgtype.BoolOID,pgtype.JSONBOID},
    "sensor_dns_question": {pgtype.TimestamptzOID,pgtype.UUIDOID,pgtype.Int4OID,pgtype.TextOID,pgtype.TextOID},
    "sensor_dns_record": {pgtype.TimestamptzOID,pgtype.UUIDOID,pgtype.TextOID,pgtype.Int4OID,pgtype.TextOID,pgtype.TextOID,pgtype.TextOID,pgtype.Int8OID,pgtype.TextOID,pgtype.JSONBOID},
    "sensor_conntrack_event": {pgtype.TimestamptzOID,pgtype.UUIDOID,pgtype.UUIDOID,pgtype.UUIDOID,pgtype.Int4OID,pgtype.Int8OID,pgtype.Int8OID,pgtype.TextOID,pgtype.Int8OID,pgtype.TextOID,pgtype.TextOID,pgtype.TextOID,pgtype.InetOID,pgtype.InetOID,pgtype.Int4OID,pgtype.Int4OID,pgtype.TextOID,pgtype.TextOID,pgtype.InetOID,pgtype.InetOID,pgtype.Int4OID,pgtype.Int4OID,pgtype.BoolOID,pgtype.BoolOID,pgtype.TextOID,pgtype.BoolOID,pgtype.BoolOID,pgtype.BoolOID,pgtype.BoolOID,pgtype.BoolOID,pgtype.BoolOID,pgtype.Int8OID,pgtype.Int8OID,pgtype.Int8OID,pgtype.BoolOID,pgtype.Int8OID,pgtype.Int8OID,pgtype.BoolOID,pgtype.Int8OID,pgtype.Int8OID,pgtype.JSONBOID},
    "sensor_identity_snapshot": {pgtype.UUIDOID,pgtype.UUIDOID,pgtype.UUIDOID,pgtype.Int4OID,pgtype.Int8OID,pgtype.TimestamptzOID,pgtype.Int8OID,pgtype.Int8OID,pgtype.TextOID,pgtype.TextOID,pgtype.JSONBOID},
    "sensor_identity_endpoint": {pgtype.UUIDOID,pgtype.Int4OID,pgtype.InetOID,pgtype.MacaddrOID,pgtype.TextOID,pgtype.TextOID,pgtype.TimestamptzOID,pgtype.JSONBOID},
    "sensor_health": {pgtype.UUIDOID,pgtype.UUIDOID,pgtype.UUIDOID,pgtype.Int4OID,pgtype.Int8OID,pgtype.TimestamptzOID,pgtype.Int8OID,pgtype.TimestamptzOID,pgtype.Int8OID,pgtype.BoolOID,pgtype.Int8OID,pgtype.Int8OID,pgtype.Int8OID,pgtype.BoolOID,pgtype.Int8OID,pgtype.Int8OID,pgtype.JSONBOID},
}

func localBulkCatalogMatches(types map[string][]uint32)error{
    for name,expected:=range localBulkNativeOIDs{
        got:=types[name]
        if len(got)!=len(expected)||len(got)!=len(sensorsor.Schema[name]){return fmt.Errorf("C1 bulk: catalog width mismatch %s",name)}
        for i,oid:=range expected{if got[i]!=oid{return fmt.Errorf("C1 bulk: catalog type mismatch %s.%s",name,sensorsor.Schema[name][i])}}
    }
    return nil
}

// Transfer ownership of native rows to the writer representation. No
// duplicate row slices or second evidence payload. B has its own decode
// and independently verifies original projection values.
func normalizeLocalBulkNative(b sensorsor.BatchSQL)error{
    if b.Evidence==nil||!b.Evidence.IsNative(){return errors.New("C1 bulk: native evidence required")}
    cache:=make(localValueCache)
    for name,table:=range b.Evidence.Tables{
        oids:=localBulkNativeOIDs[name]
        if table==nil||len(oids)==0||len(oids)!=len(table.Names)||len(table.Rows)!=0{return fmt.Errorf("C1 bulk: invalid native table %s",name)}
        for j,col:=range sensorsor.Schema[name]{if table.Names[j]!=col{return fmt.Errorf("C1 bulk: column mismatch %s",name)}}
        for _,row:=range table.NativeRows{
            if len(row)!=len(oids){return errors.New("C1 bulk: invalid native width")}
            for j,v:=range row{
                x,err:=localNativeCopyValue(cache,oids[j],v)
                if err!=nil{return fmt.Errorf("C1 bulk: %s.%s: %w",name,table.Names[j],err)}
                row[j]=x
            }
        }
    }
    return nil
}
