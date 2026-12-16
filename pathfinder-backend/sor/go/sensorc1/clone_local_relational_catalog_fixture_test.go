package sensorc1
import "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"

func localOrder(relational bool)[]string{if relational{return relationalCopyOrder};return localCopyOrder}
func localSameSchema(table *sensorsor.Columns,name string,relational bool)bool{
 if table==nil||table.Table!=name{return false}
 cols:=localSchema(relational)[name]
 if len(cols)!=len(table.Names)||len(cols)==0{return false}
 for i,c:=range cols{if table.Names[i]!=c{return false}}
 return true
}
