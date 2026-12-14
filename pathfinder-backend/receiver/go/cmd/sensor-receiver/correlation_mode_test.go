package main
import("os";"strings";"testing")
func TestCorrelationMode(t *testing.T){
 root:=func()string{p:=t.TempDir();if e:=os.Chmod(p,0750);e!=nil{t.Fatal(e)};return p}
 ready,b,c:=root(),root(),root();contract:=strings.Repeat("a",64)
 if e:=validateCorrelationMode(true,false,false,true,true,1,ready,b,c,contract,correlationReceiverAuthorization,"","","");e!=nil{t.Fatal(e)}
 for _,x:=range []struct{enabled,sor,v6,v7,wireless bool;bulk int64;c,contract,auth,archive string}{
 {false,false,true,true,true,1,c,contract,correlationReceiverAuthorization,""},
 {true,true,true,true,true,1,c,contract,correlationReceiverAuthorization,""},
 {true,false,true,true,true,1,c,contract,correlationReceiverAuthorization,""},
 {true,false,false,false,true,1,c,contract,correlationReceiverAuthorization,""},
 {true,false,false,true,false,1,c,contract,correlationReceiverAuthorization,""},
 {true,false,false,true,true,0,c,contract,correlationReceiverAuthorization,""},
 {true,false,false,true,true,1,b,contract,correlationReceiverAuthorization,""},
 {true,false,false,true,true,1,c,"bad",correlationReceiverAuthorization,""},
 {true,false,false,true,true,1,c,contract,"",""},
 {true,false,false,true,true,1,c,contract,correlationReceiverAuthorization,b},
 }{if e:=validateCorrelationMode(x.enabled,x.sor,x.v6,x.v7,x.wireless,x.bulk,ready,b,x.c,x.contract,x.auth,x.archive,"","");e==nil{t.Fatal("invalid retained mode accepted",x)}}
 if e:=validateCorrelationMode(false,true,true,true,true,1,ready,b,"","","","","","");e!=nil{t.Fatal("legacy mode changed",e)}
}
