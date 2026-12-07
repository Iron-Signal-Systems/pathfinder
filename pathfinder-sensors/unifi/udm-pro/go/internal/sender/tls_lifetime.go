package sender

import (
 "context"
 "crypto/tls"
 "net"
 "time"
)

// validityConn clamps all read/write deadlines to an immutable verification
// boundary. Neither HTTP keepalive nor clearing a caller deadline can extend
// the authenticated channel. The boundary is installed before publishing
// the TLS connection to the HTTP transport.
type validityConn struct{
 net.Conn
 until time.Time
}
func(c *validityConn) bounded(t time.Time)time.Time{
 if !c.until.IsZero()&&(t.IsZero()||c.until.Before(t)){return c.until}
 return t
}
func(c *validityConn) SetDeadline(t time.Time)error{return c.Conn.SetDeadline(c.bounded(t))}
func(c *validityConn) SetReadDeadline(t time.Time)error{return c.Conn.SetReadDeadline(c.bounded(t))}
func(c *validityConn) SetWriteDeadline(t time.Time)error{return c.Conn.SetWriteDeadline(c.bounded(t))}
func(c *validityConn) Read(b []byte)(int,error){
 if !c.until.IsZero()&&!time.Now().Before(c.until){return 0,ErrRevocation}
 return c.Conn.Read(b)
}
func(c *validityConn) Write(b []byte)(int,error){
 if !c.until.IsZero()&&!time.Now().Before(c.until){return 0,ErrRevocation}
 return c.Conn.Write(b)
}
func verifiedTLSDial(config *tls.Config,policy *RevocationPolicy,expires time.Time,timeout time.Duration)func(context.Context,string,string)(net.Conn,error){
 return verifiedTLSDialWith(config,policy,expires,timeout,(&net.Dialer{}).DialContext)
}
func verifiedTLSDialWith(config *tls.Config,policy *RevocationPolicy,expires time.Time,timeout time.Duration,dial func(context.Context,string,string)(net.Conn,error))func(context.Context,string,string)(net.Conn,error){
 return func(ctx context.Context,network,address string)(net.Conn,error){
  ctx,cancel:=context.WithTimeout(ctx,timeout);defer cancel()
  if !time.Now().Before(expires){return nil,ErrRevocation}
  ctx,limit:=context.WithDeadline(ctx,expires);defer limit()
  raw,err:=dial(ctx,network,address);if err!=nil{return nil,err}
  conn:=&validityConn{Conn:raw}
  cfg:=config.Clone()
  cfg.NextProtos=[]string{"http/1.1"}
  cfg.ClientSessionCache=nil
  tlsConn:=tls.Client(conn,cfg)
  if err=tlsConn.HandshakeContext(ctx);err!=nil{raw.Close();return nil,err}
  state:=tlsConn.ConnectionState()
  now:=time.Now()
  if err=policy.VerifyConnection(state,now);err!=nil{raw.Close();return nil,err}
  until:=expires
  // Conservative minimum across all normally verified alternative chains.
  // It can shorten reuse, never extend a validated chain's lifetime.
  for _,chain:=range state.VerifiedChains{
   for _,cert:=range chain{
    if cert.NotAfter.Before(until){until=cert.NotAfter}
   }
  }
  // Bound reuse even when certificate and CRL validity are long. Rotation
  // also cancels outstanding generation contexts and closes idle sockets.
  if ceiling:=now.Add(5*time.Minute);ceiling.Before(until){until=ceiling}
  if !now.Before(until){raw.Close();return nil,ErrRevocation}
  conn.until=until
  if err=conn.SetDeadline(time.Time{});err!=nil{raw.Close();return nil,err}
  return tlsConn,nil
 }
}
