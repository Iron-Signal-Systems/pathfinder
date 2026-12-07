package publisher
import("os";"testing")
func TestStickyDatabaseSocketPolicy(t *testing.T){
 mode:=os.ModeDir|os.ModeSticky|0777
 if e:=validateStickySocket("/tmp",mode,0,770,770);e!=nil{t.Fatal(e)}
 for _,v:=range []struct{dir string;mode os.FileMode;owner,socket,postgres uint32}{
  {"/tmp",0777,0,770,770},{"/tmp",mode,1000,770,770},{"/tmp",mode,0,1000,770},{"/tmp",mode,0,0,0},{"/var/tmp",mode,0,770,770},{"/tmp",os.ModeSticky|0775,0,770,770},
 }{if e:=validateStickySocket(v.dir,v.mode,v.owner,v.socket,v.postgres);e==nil{t.Fatal("unsafe socket accepted",v)}}
}
