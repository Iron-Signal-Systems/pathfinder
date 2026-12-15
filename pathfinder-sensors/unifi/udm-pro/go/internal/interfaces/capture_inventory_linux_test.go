//go:build linux

package interfaces

import(
 "os"
 "path/filepath"
 "testing"
)
func TestCaptureInventoryTypes(t *testing.T){
 root:=t.TempDir()
 for _,tc:=range []struct{name,index,typ string}{{"eth0","2","1"},{"wlan0","3","1"},{"lo","1","772"},{"replaced","9","1"},{"bad","5","65536"}}{
  dir:=filepath.Join(root,tc.name)
  if err:=os.Mkdir(dir,0700);err!=nil{t.Fatal(err)}
  for k,v:=range map[string]string{"ifindex":tc.index,"type":tc.typ}{
   if err:=os.WriteFile(filepath.Join(dir,k),[]byte(v+"\n"),0600);err!=nil{t.Fatal(err)}
  }
 }
 list:=[]Interface{{Name:"eth0",Index:2,MTU:9216,AdminUp:true},{Name:"wlan0",Index:3,MTU:1500,AdminUp:true},{Name:"lo",Index:1,MTU:65536,AdminUp:true},{Name:"replaced",Index:4,MTU:1500,AdminUp:true},{Name:"bad",Index:5,MTU:1500,AdminUp:true},{Name:"missing",Index:6,MTU:1500,AdminUp:true}}
 out:=captureLinksAt(root,list)
 if len(out)!=len(list){t.Fatal(len(out))}
 for i,typ:=range []uint16{1,1,772}{
  if !out[i].HardwareTypeKnown||out[i].HardwareType!=typ{t.Fatal(out[i])}
 }
 for _,l:=range out[3:]{if l.HardwareTypeKnown{t.Fatal(l)}}
}
func TestCaptureInventoryNative(t *testing.T){
 links,err:=DiscoverCaptureLinks()
 if err!=nil{t.Fatal(err)}
 decisions,err:=PlanEthernetCapture(links)
 if err!=nil{t.Fatal(err)}
 if len(decisions)==0{t.Fatal("empty native interface inventory")}
 for _,d:=range decisions{if d.Eligible&&d.HardwareType!=1{t.Fatal(d)}}
}
