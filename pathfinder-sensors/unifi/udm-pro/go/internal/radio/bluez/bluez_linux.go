//go:build linux && (arm64 || amd64)

package bluez

import (
 "context"
 "errors"
 "fmt"
 "net"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/radio/bluetooth"
 "github.com/godbus/dbus/v5"
)

const adapterInterface="org.bluez.Adapter1"

type adapterSession struct{
 call func(context.Context,string,...interface{})error
 closeConnection func()error
}

// Close releases this client's session only. Disconnect even on failure;
// BlueZ associates discovery ownership with the unique bus connection.
func (s *adapterSession) Close(ctx context.Context)error{
 stopErr:=s.call(ctx,adapterInterface+".StopDiscovery")
 return errors.Join(stopErr,s.closeConnection())
}

type sessionConnector func(context.Context)(*adapterSession,error)

func sessionProvider(connect sessionConnector) bluetooth.OpenSession {
 return func(ctx context.Context,mode bluetooth.Mode)(bluetooth.Session,error){
  if mode!=bluetooth.LE&&mode!=bluetooth.Classic{return nil,errors.New("unsupported discovery transport")}
  s,err:=connect(ctx)
  if err!=nil{return nil,err}
  filter:=map[string]dbus.Variant{
   "Transport":dbus.MakeVariant(string(mode)),
   "DuplicateData":dbus.MakeVariant(true),
   "Discoverable":dbus.MakeVariant(false),
  }
  if err=s.call(ctx,adapterInterface+".SetDiscoveryFilter",filter);err!=nil{return nil,errors.Join(err,s.closeConnection())}
  if err=s.call(ctx,adapterInterface+".StartDiscovery");err!=nil{return nil,errors.Join(err,s.closeConnection())}
  return s,nil
 }
}

// Private Unix-domain connection with bounded authentication and Hello.
// Do not use a shared bus connection or attach its lifetime to the start
// operation context, which the scheduler cancels after a successful open.
func connectBlueZ(socket string,controller uint16) sessionConnector {
 return func(ctx context.Context)(*adapterSession,error){
  deadline,ok:=ctx.Deadline()
  if !ok{return nil,errors.New("BlueZ start requires deadline")}
  raw,err:=(&net.Dialer{}).DialContext(ctx,"unix",socket)
  if err!=nil{return nil,err}
  if err=raw.SetDeadline(deadline);err!=nil{raw.Close();return nil,err}
  stop:=context.AfterFunc(ctx,func(){raw.Close()})
  defer stop()
  conn,err:=dbus.NewConn(raw)
  if err!=nil{raw.Close();return nil,err}
  if err=conn.Auth(nil);err!=nil{conn.Close();return nil,err}
  if err=conn.Hello();err!=nil{conn.Close();return nil,err}
  if !stop()||ctx.Err()!=nil{conn.Close();return nil,ctx.Err()}
  if err=raw.SetDeadline(time.Time{});err!=nil{conn.Close();return nil,err}
  obj:=conn.Object("org.bluez",dbus.ObjectPath(fmt.Sprintf("/org/bluez/hci%d",controller)))
  return &adapterSession{
   call:func(ctx context.Context,method string,args ...interface{})error{return obj.CallWithContext(ctx,method,0,args...).Err},
   closeConnection:conn.Close,
  },nil
 }
}

// Open returns a private BlueZ discovery-session provider.
func Open(socket string,controller uint16) bluetooth.OpenSession{return sessionProvider(connectBlueZ(socket,controller))}
