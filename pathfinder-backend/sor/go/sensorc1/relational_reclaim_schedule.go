package sensorc1

import (
 "context"
 "errors"
 "net"
 "strings"
 "time"

 "github.com/jackc/pgx/v5/pgconn"
)

// The native discovery and release workers independently open validated
// PostgreSQL sessions. A failed or ambiguous release is rediscovered from
// the authoritative slot generation; the connection itself proves nothing.
type reclaimConnectionFactory func(context.Context)(*relationalAReclaimer,error)

// Only recognized transport faults and deadlines permit rediscovery.
// SQL constraint, proof, identity and count errors remain fatal.
func reclaimTransient(err error)bool{
 if err==nil{return false}
 if errors.Is(err,context.DeadlineExceeded){return true}
 var sql *pgconn.PgError
 if errors.As(err,&sql){return strings.HasPrefix(sql.Code,"08")||sql.Code=="57P01"||sql.Code=="57P02"||sql.Code=="57P03"}
 var n net.Error
 return pgconn.SafeToRetry(err)||errors.As(err,&n)
}
// A simultaneous deadline must not turn an unrelated proof/SQL error
// into a retry. Only an explicit query cancellation is deadline-scoped.
func reclaimRetryable(err error,deadline bool)bool{
 if reclaimTransient(err){return true}
 if !deadline{return false}
 var sql *pgconn.PgError
 return errors.Is(err,context.Canceled)||(errors.As(err,&sql)&&sql.Code=="57014")
}
func closeReclaimConnection(a *relationalAReclaimer){
 if a!=nil&&a.conn!=nil{ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel();_ = a.conn.Close(ctx)}
}
