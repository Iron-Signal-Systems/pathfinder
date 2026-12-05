package sensorc1
import (
 "testing"
 "github.com/jackc/pgx/v5/pgtype"
)
func TestRelationalNativeTextIsNotCopyEscape(t *testing.T){
 c:=make(localValueCache)
 for _,s:=range []string{`\N`,"","no_record","not_known"}{
  got,err:=localNativeCopyValue(c,pgtype.TextOID,s,true)
  if err!=nil||got!=s{t.Fatalf("literal %q: %v %v",s,got,err)}
 }
 got,err:=localNativeCopyValue(c,pgtype.TextOID,nil,true)
 if err!=nil||got!=nil{t.Fatal("typed NULL lost",got,err)}
 got,err=localNativeCopyValue(c,pgtype.TextOID,`\N`)
 if err!=nil||got!=nil{t.Fatal("legacy NULL contract changed",got,err)}
}
