package main
import("bytes";"strings";"testing")
func TestProjectionEnrollment(t *testing.T){
 var out bytes.Buffer
 pub,ack:=strings.Repeat("ab",32),strings.Repeat("cd",32)
 epoch:="00000000-0000-4000-8000-000000000001"
 if e:=projectionEnrollmentSQL(&out,"sor-a","optic",epoch,pub,ack,"review ' owner");e!=nil{t.Fatal(e)}
 s:=out.String();if !strings.Contains(s,",false,")||!strings.Contains(s,pub)||!strings.Contains(s,ack)||strings.Contains(s,"review ' owner")||strings.Contains(s,"ON CONFLICT"){t.Fatal(s)}
 for _,pair:=range [][2]string{{pub,pub},{strings.Repeat("00",32),ack},{"bad",ack}}{if e:=projectionEnrollmentSQL(&out,"sor-a","optic",epoch,pair[0],pair[1],"review");e==nil{t.Fatal("invalid key accepted")}}
}
