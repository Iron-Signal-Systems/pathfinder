package sensorc1

import(
 "context"
 "errors"
 "reflect"
 "strings"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/jackc/pgx/v5"
)
var errWirelessPartitionPending=errors.New("C1 live: wireless partition demand pending")

type wirelessSQLContract struct{
 table string
 schema map[string][]string
 types map[string][]uint32
}
func prepareWirelessSQL(ctx context.Context,conn *pgx.Conn,stream string,writer bool)(*wirelessSQLContract,error){
 table:=sensorsor.WirelessBase(stream);if table==""||conn==nil{return nil,errors.New("invalid wireless SQL family")}
 var db string
 if err:=conn.QueryRow(ctx,"SELECT current_database()").Scan(&db);err!=nil{return nil,err}
 if db!=CloneDatabase{return nil,errors.New("wireless candidate requires isolated clone")}
 schema:=sensorsor.WirelessColumns()
 order:=[]string{table}
 if err:=localCatalogPrivileges(ctx,conn,order,writer);err!=nil{return nil,err}
 types,err:=localCatalogTypesFor(ctx,conn,order,schema,true,true);if err!=nil{return nil,err}
 return &wirelessSQLContract{table:table,schema:schema,types:types},nil
}
func(c *wirelessSQLContract)validateWindow(e *sensorsor.Evidence)error{
 if e==nil||!e.IsNative()||!e.IsRelational()||len(e.Tables)!=1||e.Count<1{return errors.New("invalid wireless projection")}
 t:=e.Tables[c.table]
 if t==nil||t.RowCount()!=e.Count||t.NativeRows==nil||len(t.Rows)!=0||!reflect.DeepEqual(t.Names,c.schema[c.table]){return errors.New("wireless projection mismatch")}
 return nil
}
func(c *wirelessSQLContract)query()string{
 return "SELECT "+strings.Join(c.schema[c.table],",")+" FROM pathfinder."+c.table+" WHERE batch_id=$1::text::uuid ORDER BY record_ordinal"
}
