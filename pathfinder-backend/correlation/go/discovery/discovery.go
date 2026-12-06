// Package discovery imports bounded, commit-ordered archive candidates into
// the independent correlation database. It does not grant B acceptance.
package discovery

import (
 "context"
 "encoding/json"
 "errors"
 "fmt"
 "time"

 "github.com/jackc/pgx/v5"
)

const PageSize=256
const IdleInterval=5*time.Second

type Result struct{ Staged int; Cursor,Head int64 }

// Poll uses a bounded read-only source snapshot. Local state and source
// head/anchor must agree, including after restart. The page and cursor are
// committed together by the target database function.
func Poll(ctx context.Context,source,target *pgx.Conn)(Result,error){
 var out Result
 if ctx==nil||source==nil||target==nil||source==target{return out,errors.New("separate source and target required")}
 var catalog *string
 var anchor []byte
 if e:=target.QueryRow(ctx,"SELECT catalog_id::text,last_id,last_pin FROM correlation.discovery_status").Scan(&catalog,&out.Cursor,&anchor);e!=nil{return out,e}
 tx,e:=source.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.RepeatableRead,AccessMode:pgx.ReadOnly});if e!=nil{return out,e}
 defer func(){c,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel();_ = tx.Rollback(c)}()
 var id string
 if e=tx.QueryRow(ctx,"SELECT catalog_id::text,last_id FROM archive_catalog.correlation_feed_status").Scan(&id,&out.Head);e!=nil{return out,e}
 if (catalog!=nil&&*catalog!=id)||out.Head<out.Cursor{return out,errors.New("source catalog changed or rewound")}
 var currentAnchor []byte
 if out.Cursor>0{
  if e=tx.QueryRow(ctx,"SELECT to_jsonb(d) FROM archive_catalog.correlation_discovery d WHERE discovery_id=$1",out.Cursor).Scan(&currentAnchor);e!=nil{return out,e}
  // JSONB textual order and representation are stable within PostgreSQL.
  // The target also compares semantic JSONB equality under its row lock.
  if string(currentAnchor)!=string(anchor){return out,errors.New("source anchor conflicts with local checkpoint")}
 }
 // A bound, unchanged head has no work. The source UUID and exact anchor
 // were still checked in this snapshot. Avoid a zero-row query, JSON
 // encoding and a target row-lock/write every idle poll. An unbound empty
 // catalog must still pass through stage_page to persist its identity.
 if catalog!=nil&&out.Head==out.Cursor{
  if e=tx.Commit(ctx);e!=nil{return out,e}
  return out,nil
 }
 rows,e:=tx.Query(ctx,"SELECT discovery_id,to_jsonb(d) FROM archive_catalog.correlation_discovery d WHERE discovery_id>$1 AND discovery_id<=$2 ORDER BY discovery_id LIMIT $3",out.Cursor,out.Head,PageSize)
 if e!=nil{return out,e}
 page:=make([]json.RawMessage,0,PageSize)
 next:=out.Cursor
 for rows.Next(){
  var n int64;var pin []byte
  if e=rows.Scan(&n,&pin);e!=nil{rows.Close();return out,e}
  if n!=next+1||len(pin)>8192||!json.Valid(pin){rows.Close();return out,errors.New("invalid or noncontiguous candidate")}
  next=n;page=append(page,json.RawMessage(pin))
 }
 e=rows.Err();rows.Close();if e!=nil{return out,e}
 expected:=out.Head-out.Cursor;if expected>PageSize{expected=PageSize}
 if int64(len(page))!=expected{return out,errors.New("incomplete discovery page")}
 if e=tx.Commit(ctx);e!=nil{return out,e}
 payload,e:=json.Marshal(page);if e!=nil{return out,e}
 var a any
 if currentAnchor!=nil{a=string(currentAnchor)}
 // Bind JSON as text and cast server-side. No untrusted SQL construction.
 if e=target.QueryRow(ctx,"SELECT correlation.stage_page($1::uuid,$2,$3,$4::text::jsonb,$5::text::jsonb)",id,out.Cursor,out.Head,a,string(payload)).Scan(&out.Staged);e!=nil{return out,e}
 if out.Staged!=len(page){return out,fmt.Errorf("unexpected staged count %d",out.Staged)}
 out.Cursor=next
 return out,nil
}

// Productive bounded passes immediately continue, as in the FI efficiency
// improvement. Empty/dependency-only passes wait. Cancellation interrupts
// idle waiting; errors are returned to the independent service supervisor.
func Run(ctx context.Context,idle time.Duration,pass func(context.Context)(int,error))error{
 if ctx==nil||pass==nil||idle<250*time.Millisecond||idle>time.Minute{return errors.New("invalid discovery scheduler")}
 for{
  if ctx.Err()!=nil{return nil}
  n,e:=pass(ctx);if e!=nil{if ctx.Err()!=nil{return nil};return e}
  if n<0{return errors.New("invalid progress count")}
  if n>0{continue}
  t:=time.NewTimer(idle)
  select{case <-ctx.Done():t.Stop();return nil;case <-t.C:}
 }
}
