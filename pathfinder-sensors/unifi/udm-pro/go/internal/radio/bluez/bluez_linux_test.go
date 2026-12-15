//go:build linux && (arm64 || amd64)

package bluez

import(
 "context"
 "errors"
 "reflect"
 "testing"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/radio/bluetooth"
 "github.com/godbus/dbus/v5"
)

func TestSessionOwnership(t *testing.T){
 var calls []string
 provider:=sessionProvider(func(context.Context)(*adapterSession,error){
  calls=append(calls,"connect")
  return &adapterSession{call:func(_ context.Context,m string,args ...interface{})error{
   calls=append(calls,m)
   if m==adapterInterface+".SetDiscoveryFilter"{
    f:=args[0].(map[string]dbus.Variant)
    if f["Transport"].Value()!="le"||f["DuplicateData"].Value()!=true||f["Discoverable"].Value()!=false{t.Fatal(f)}
   }
   return nil
  },closeConnection:func()error{calls=append(calls,"disconnect");return nil}},nil
 })
 s,err:=provider(context.Background(),bluetooth.LE)
 if err!=nil{t.Fatal(err)}
 if err=s.Close(context.Background());err!=nil{t.Fatal(err)}
 want:=[]string{"connect",adapterInterface+".SetDiscoveryFilter",adapterInterface+".StartDiscovery",adapterInterface+".StopDiscovery","disconnect"}
 if !reflect.DeepEqual(calls,want){t.Fatal(calls)}
}
func TestSessionFailureClosesConnection(t *testing.T){
 marker:=errors.New("test failure")
 for _,failure:=range []string{"SetDiscoveryFilter","StartDiscovery","StopDiscovery"}{
  closed:=0
  provider:=sessionProvider(func(context.Context)(*adapterSession,error){
   return &adapterSession{call:func(_ context.Context,m string,_ ...interface{})error{
    if m==adapterInterface+"."+failure{return marker};return nil
   },closeConnection:func()error{closed++;return nil}},nil
  })
  s,err:=provider(context.Background(),bluetooth.Classic)
  if failure=="StopDiscovery"{if err!=nil{t.Fatal(err)};err=s.Close(context.Background())}
  if !errors.Is(err,marker)||closed!=1{t.Fatalf("%s %v closed=%d",failure,err,closed)}
 }
}
