// Package scheduler dispatches due originals to persistent bounded workers.
// Discovery runs independently. Only one scheduler owns a target database.
package scheduler

import (
 "context"
 "errors"
 "fmt"
 "strings"
 "sync"
 "time"
 "unicode/utf8"

 "github.com/jackc/pgx/v5"
)

const DefaultWorkers=2
const MaxWorkers=8
const DefaultIdle=5*time.Second
const lockKey int64=0x5046434f525231

type Job struct{ ID,Attempts int64; Pin []byte }
type Project func(context.Context,*pgx.Conn,int64,[]byte)(complete,changed bool,err error)
type Event struct{ ID int64; Outcome string; Changed bool; Err error }
type Config struct{
 Idle,JobTimeout time.Duration
 Report func(Event)
 // Wake is an optional coalesced discovery notification, not custody authority.
 Wake <-chan struct{}
 // Classify may identify custody conflicts or missing archived files.
 // Unrecognized errors use retryable_error.
 Classify func(error)string
}
type result struct{job Job; complete,changed,closed bool; err error}

func retryDelay(attempt int64,outcome string)time.Duration{
 base,capDelay:=5*time.Second,5*time.Minute
 switch outcome{
 case "awaiting_retirement":base,capDelay=5*time.Second,time.Minute
 case "unavailable":base,capDelay=30*time.Second,15*time.Minute
 case "conflict":base,capDelay=5*time.Minute,time.Hour
 }
 for i:=int64(0);i<attempt&&base<capDelay;i++{base*=2}
 if base>capDelay{return capDelay};return base
}
func boundedError(e error)string{
 if e==nil{return ""}
 s:=strings.ReplaceAll(strings.ToValidUTF8(e.Error(),"?"),"\x00","?")
 if len(s)>4096{s=s[:4096];for !utf8.ValidString(s){s=s[:len(s)-1]}}
 return s
}
func due(ctx context.Context,db *pgx.Conn,active map[int64]struct{},limit int)([]Job,error){
 excluded:=make([]int64,0,len(active))
 for id:=range active{excluded=append(excluded,id)}
 rows,e:=db.Query(ctx,`SELECT p.discovery_id,p.attempts,c.source_pin
 FROM correlation.pending_original p JOIN correlation.original_candidate c USING(discovery_id)
 WHERE p.next_attempt_at<=statement_timestamp() AND NOT (p.discovery_id=ANY($1::bigint[]))
 ORDER BY p.next_attempt_at,p.discovery_id LIMIT $2`,excluded,limit)
 if e!=nil{return nil,e};defer rows.Close()
 out:=make([]Job,0,limit)
 for rows.Next(){var j Job;if e=rows.Scan(&j.ID,&j.Attempts,&j.Pin);e!=nil{return nil,e};out=append(out,j)}
 return out,rows.Err()
}
func deferJob(ctx context.Context,db *pgx.Conn,j Job,outcome string,err error)error{
 delay:=retryDelay(j.Attempts,outcome)
 tag,e:=db.Exec(ctx,`UPDATE correlation.pending_original SET
 attempts=attempts+1,next_attempt_at=clock_timestamp()+($3::bigint*interval '1 millisecond'),
 last_outcome=$4,last_error=nullif($5,'')
 WHERE discovery_id=$1 AND attempts=$2`,j.ID,j.Attempts,delay.Milliseconds(),outcome,boundedError(err))
 if e!=nil{return e}
 if tag.RowsAffected()==1{return nil}
 // A commit with uncertain response may already have completed. Do not
 // recreate pending work. Any other mutation is an ownership violation.
 var done bool
 if e=db.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM correlation.projected_original WHERE discovery_id=$1)",j.ID).Scan(&done);e!=nil{return e}
 if !done{return errors.New("pending retry ownership conflict")}
 return nil
}

// Run owns one dedicated dispatch connection and one dedicated connection
// per worker, none shared with discovery. The caller closes them after Run.
// The session lock fences competing dispatchers; no DB transaction or row
// lock is held during COLD reads. In-flight jobs remain durable pending rows
// until their atomic projection commit, so restart requires no lease sweep.
func Run(ctx context.Context,dispatch *pgx.Conn,workers []*pgx.Conn,cfg Config,project Project)error{
 if ctx==nil||dispatch==nil||project==nil||len(workers)<1||len(workers)>MaxWorkers||cfg.Idle<250*time.Millisecond||cfg.Idle>time.Minute||cfg.JobTimeout<time.Second||cfg.JobTimeout>time.Hour{return errors.New("invalid projection scheduler configuration")}
 seen:=map[*pgx.Conn]bool{dispatch:true}
 for _,c:=range workers{if c==nil||seen[c]{return errors.New("scheduler connections must be distinct")};seen[c]=true}
 var locked bool
 if e:=dispatch.QueryRow(ctx,"SELECT pg_try_advisory_lock($1)",lockKey).Scan(&locked);e!=nil{return e}
 if !locked{return errors.New("correlation scheduler already active")}
 defer func(){
  c,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
  var released bool
  if e:=dispatch.QueryRow(c,"SELECT pg_advisory_unlock($1)",lockKey).Scan(&released);e!=nil||!released{
   // A canceled pgx query may already be closing the session. Explicitly
   // close on uncertain unlock rather than return a reusable connection.
   closeCtx,stop:=context.WithTimeout(context.Background(),5*time.Second);defer stop()
   _ = dispatch.Close(closeCtx)
  }
 }()
 run,cancel:=context.WithCancel(ctx)
 jobs:=make(chan Job,len(workers))
 results:=make(chan result,len(workers))
 var wg sync.WaitGroup
 for _,db:=range workers{
  wg.Add(1)
  go func(db *pgx.Conn){
   defer wg.Done()
   for{
    select{
    case <-run.Done():return
    case j:=<-jobs:
     if run.Err()!=nil{return}
     c,stop:=context.WithTimeout(run,cfg.JobTimeout)
     complete,changed,e:=project(c,db,j.ID,j.Pin)
     stop()
     closed:=db.IsClosed()
     if closed{e=fmt.Errorf("worker connection closed: %v",e)}
     select{case results<-result{j,complete,changed,closed,e}:case <-run.Done():return}
    }
   }
  }(db)
 }
 defer func(){cancel();wg.Wait()}()
 active:=make(map[int64]struct{},len(workers))
 for{
  if ctx.Err()!=nil{return nil}
  free:=len(workers)-len(active)
  if free>0{
   batch,e:=due(run,dispatch,active,free);if e!=nil{if ctx.Err()!=nil{return nil};return e}
   for _,j:=range batch{active[j.ID]=struct{}{};jobs<-j}
  }
  // While all slots are busy, wait for completion instead of polling SQL.
  // When there are spare slots, a bounded idle poll discovers newly staged
  // originals. Any completion wakes dispatch immediately.
  var timer *time.Timer
  var wake <-chan time.Time
  var discovered <-chan struct{}
  if len(active)<len(workers){timer=time.NewTimer(cfg.Idle);wake=timer.C;discovered=cfg.Wake}
  select{
  case <-ctx.Done():if timer!=nil{timer.Stop()};return nil
  case <-wake:
  case _,ok:=<-discovered:if timer!=nil{timer.Stop()};if !ok{cfg.Wake=nil}
  case r:=<-results:
   if timer!=nil{timer.Stop()}
   delete(active,r.job.ID)
   if ctx.Err()!=nil{return nil}
   if r.closed{return errors.New("projection worker connection lost; supervisor restart required")}
   ev:=Event{ID:r.job.ID,Changed:r.changed,Err:r.err}
   if r.err==nil&&r.complete{
    ev.Outcome="projected"
   }else{
    ev.Outcome="awaiting_retirement"
    if r.err!=nil{
     ev.Outcome="retryable_error"
     if cfg.Classify!=nil{switch v:=cfg.Classify(r.err);v{case "conflict","unavailable":ev.Outcome=v}}
    }
    if e:=deferJob(run,dispatch,r.job,ev.Outcome,r.err);e!=nil{if ctx.Err()!=nil{return nil};return e}
   }
   if cfg.Report!=nil{cfg.Report(ev)}
  }
 }
}
