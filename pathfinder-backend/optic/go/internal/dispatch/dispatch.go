// Package dispatch connects bounded parser contracts to durable processing
// admission. Only the integrated runtime owns dispatch; no provider is implicit.
package dispatch

import(
 "context"
 "errors"
 "io"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/custody"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/processing"
)
type Work struct{
 Job processing.Job
 StoredBytes int64
 Token [16]byte
 Sealed bool
}
type Journal interface{
 Claim(context.Context,[]string,time.Duration,time.Duration,int)(Work,bool,error)
 Sink(Work) processing.Sink
 Accept(context.Context,Work,int,int64)error
 Finish(context.Context,Work,string)(string,error)
}
type Config struct{
 Limits processing.Limits
 Timeout,JournalTimeout,Retry time.Duration
 MaxAttempts,MaxJobRecords int
 MaxJobPayloadBytes int64
}
// SessionFactory creates a fresh stateful parser for each artifact/retry.
type SessionFactory func()(processing.Parser,func()error,error)
type MetadataFactory func()(processing.Parser,func()(processing.ProviderMetadata,error),error)
type MetadataSink interface{
 SealProvider(context.Context,processing.Proof,processing.ProviderMetadata)error
}
type Dispatcher struct{
 Config Config
 Store custody.Store
 Journal Journal
 Parsers map[string]processing.Parser
 Factories map[string]SessionFactory
 MetadataFactories map[string]MetadataFactory
 Framers map[string]processing.Framer
}
type Result struct{JobID int64;State string}
type deferredSeal struct{processing.Sink;proof *processing.Proof}
func(s *deferredSeal)Seal(_ context.Context,p processing.Proof)error{
 if s.proof!=nil{return errors.New("duplicate stream proof")};s.proof=&p;return nil
}
type limitedSink struct{processing.Sink;remaining int64}
func(s *limitedSink)Stage(ctx context.Context,b processing.Batch)error{
 if b.PayloadBytes<1||int64(b.PayloadBytes)>s.remaining{return errors.New("job staging byte ceiling exceeded")}
 s.remaining-=int64(b.PayloadBytes);return s.Sink.Stage(ctx,b)
}
func(d Dispatcher)Step(ctx context.Context)(Result,bool,error){
 c:=d.Config
 if d.Journal==nil||c.Timeout<=0||c.Timeout>time.Hour||c.JournalTimeout<=0||c.JournalTimeout>time.Minute||c.Retry<time.Minute||c.Retry>24*time.Hour||c.MaxAttempts<1||c.MaxAttempts>16||c.MaxJobRecords<1||c.MaxJobRecords>1000000||c.MaxJobPayloadBytes<1||c.MaxJobPayloadBytes>1<<30||c.Limits.MaxRecords>int64(c.MaxJobRecords){return Result{},false,errors.New("invalid processing dispatch configuration")}
 if len(d.Parsers)+len(d.Factories)+len(d.MetadataFactories)==0{return Result{},false,nil}
 profiles:=make([]string,0,len(d.Parsers)+len(d.Factories)+len(d.MetadataFactories));for k,v:=range d.Parsers{if k==""||v==nil{return Result{},false,errors.New("invalid parser registry")};profiles=append(profiles,k)}
 for k,v:=range d.Factories{if k==""||v==nil||d.Parsers[k]!=nil{return Result{},false,errors.New("invalid or duplicate stateful parser profile")};profiles=append(profiles,k)}
 for k,v:=range d.MetadataFactories{if k==""||v==nil||d.Parsers[k]!=nil||d.Factories[k]!=nil{return Result{},false,errors.New("invalid metadata parser profile")};profiles=append(profiles,k)}
 for k,v:=range d.Framers{if v==nil||(d.Parsers[k]==nil&&d.Factories[k]==nil&&d.MetadataFactories[k]==nil){return Result{},false,errors.New("unbound record framer")}}
 q,stop:=context.WithTimeout(ctx,c.JournalTimeout)
 w,ok,e:=d.Journal.Claim(q,profiles,c.Timeout+c.JournalTimeout+time.Minute,c.Retry,c.MaxAttempts);stop()
 if e!=nil||!ok{return Result{},false,e}
 result:=Result{JobID:w.Job.JobID,State:"PROCESSING_RETRY"}
 op,cancel:=context.WithTimeout(ctx,c.Timeout)
 e=d.process(op,w);cancel()
 if e==nil{result.State="PROCESSING_ACCEPTED"}
 q,stop=context.WithTimeout(context.WithoutCancel(ctx),c.JournalTimeout)
 actual,finishErr:=d.Journal.Finish(q,w,result.State);stop()
 if finishErr!=nil{result.State="PROCESSING_UNRESOLVED";return result,true,finishErr}
 result.State=actual
 if actual=="PROCESSING_ACCEPTED"{return result,true,nil}
 return result,true,e
}
func(d Dispatcher)process(ctx context.Context,w Work)error{
 c:=d.Config;parse:=d.Parsers[w.Job.ParserProfile]
 if (parse==nil&&d.Factories[w.Job.ParserProfile]==nil&&d.MetadataFactories[w.Job.ParserProfile]==nil)||w.Token==[16]byte{}||w.Job.JobID<1||w.StoredBytes<1{return errors.New("invalid admitted processing job")}
 if !w.Sealed{
  var finish func()error
  var metadata func()(processing.ProviderMetadata,error)
  if factory:=d.MetadataFactories[w.Job.ParserProfile];factory!=nil{var e error;parse,metadata,e=factory();if e!=nil{return e};if parse==nil||metadata==nil{return errors.New("invalid metadata parser session")}}
  if factory:=d.Factories[w.Job.ParserProfile];factory!=nil{var e error;parse,finish,e=factory();if e!=nil{return e};if parse==nil||finish==nil{return errors.New("invalid parser session")}}
  s:=d.Journal.Sink(w);if s==nil{return errors.New("missing stage sink")}
  stage:=&limitedSink{Sink:s,remaining:c.MaxJobPayloadBytes}
  sink:=&deferredSeal{Sink:stage}
  receipt:=custody.Receipt{SHA256:w.Job.ArtifactSHA256,OriginalBytes:w.Job.OriginalBytes,StoredBytes:w.StoredBytes}
  e:=d.Store.ReadVerified(ctx,receipt,func(r io.Reader)error{
   frame:=d.Framers[w.Job.ParserProfile];if frame==nil{frame=processing.LineFrame}
   _,err:=processing.ProcessRecords(ctx,w.Job,c.Limits,r,frame,parse,sink);return err
  })
  if e!=nil{return e};if sink.proof==nil{return errors.New("missing verified stream proof")}
  if finish!=nil{if e=finish();e!=nil{return e}}
  if metadata!=nil{
   v,e:=metadata();if e!=nil{return e};ms,ok:=s.(MetadataSink);if !ok{return errors.New("provider metadata sink unavailable")}
   if e=ms.SealProvider(ctx,*sink.proof,v);e!=nil{return e}
  }else if e=s.Seal(ctx,*sink.proof);e!=nil{return e}
 }
 return d.Journal.Accept(ctx,w,c.MaxJobRecords,c.MaxJobPayloadBytes)
}
