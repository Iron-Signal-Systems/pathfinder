package sensorc1
import "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
var relationalCopyOrder=[]string{"sensor_observation","sensor_dns_question","sensor_dns_record","sensor_enrichment_name","sensor_conntrack_event","sensor_identity_snapshot","sensor_identity_endpoint","sensor_health","sensor_health_interface","sensor_health_storage","sensor_health_lifecycle"}
func localOrder(relational bool)[]string{if relational{return relationalCopyOrder};return localCopyOrder}
func localSchema(relational bool)map[string][]string{if relational{return sensorsor.RelationalSchema};return sensorsor.Schema}
func localFamilyTables(base string,relational bool)[]string{
 names:=[]string{base}
 switch base{
 case "sensor_observation":names=append(names,"sensor_dns_question","sensor_dns_record");if relational{names=append(names,"sensor_enrichment_name")}
 case "sensor_identity_snapshot":names=append(names,"sensor_identity_endpoint")
 case "sensor_health":if relational{names=append(names,"sensor_health_interface","sensor_health_storage","sensor_health_lifecycle")}
 }
 return names
}
func localAllowedTable(base,name string,relational bool)bool{for _,n:=range localFamilyTables(base,relational){if n==name{return true}};return false}
func localSameSchema(table *sensorsor.Columns,name string,relational bool)bool{
 if table==nil||table.Table!=name{return false}
 cols:=localSchema(relational)[name]
 if len(cols)!=len(table.Names)||len(cols)==0{return false}
 for i,c:=range cols{if table.Names[i]!=c{return false}}
 return true
}
