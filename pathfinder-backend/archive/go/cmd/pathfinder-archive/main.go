//go:build freebsd || linux

// Run one independently provisioned archive role per process.
package main

import (
 "context"
 "errors"
 "flag"
 "fmt"
 "io"
 "log"
 "os"
 "os/signal"
 "path/filepath"
 "strings"
 "syscall"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/archive/go/catalog"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/archive/go/custody"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/jackc/pgx/v5"
)

type config struct {
 role,ready,cold,feed,proof,ack,state,zstd,database string
 level int
 reserve uint64
 interval,timeout time.Duration
 once bool
}

func main(){
 if e:=run();e!=nil{log.Printf("PATHFINDER_ARCHIVE_STOPPED: %v",e);os.Exit(1)}
}

func roots(c config)error{
 var paths []string
 switch c.role{
 case "writer":paths=[]string{c.ready,c.cold,c.feed}
 case "verifier":paths=[]string{c.ready,c.cold,c.feed,c.proof}
 case "catalog":paths=[]string{c.ready,c.cold,c.feed,c.proof,c.ack}
 default:return errors.New("invalid archive role")
 }
 paths=append(paths,c.state)
 infos:=make([]os.FileInfo,0,len(paths))
 for n,p:=range paths{
  if !filepath.IsAbs(p)||filepath.Clean(p)!=p||p=="/"{return errors.New("absolute canonical roots required")}
  actual,e:=filepath.EvalSymlinks(p);if e!=nil{return e}
  if actual!=p{return custody.ErrConflict}
  i,e:=os.Lstat(p);if e!=nil{return e}
  perm:=os.FileMode(0750);if n==len(paths)-1{perm=0700}
  if !i.IsDir()||i.Mode().Perm()!=perm{return fmt.Errorf("wrong root permissions: %s",p)}
  for j,prior:=range infos{
   q:=paths[j]
   if os.SameFile(i,prior)||p==q||strings.HasPrefix(p,q+"/")||strings.HasPrefix(q,p+"/"){return custody.ErrConflict}
  }
  infos=append(infos,i)
 }
 return nil
}

func lockRole(root string)(*os.File,error){
 path:=filepath.Join(root,"service.lock")
 fd,e:=syscall.Open(path,syscall.O_CREAT|syscall.O_RDWR|syscall.O_NOFOLLOW,0600);if e!=nil{return nil,e}
 f:=os.NewFile(uintptr(fd),path)
 info,e:=f.Stat()
 if e!=nil||!info.Mode().IsRegular()||info.Mode().Perm()!=0600{f.Close();return nil,custody.ErrConflict}
 if e=syscall.Flock(fd,syscall.LOCK_EX|syscall.LOCK_NB);e!=nil{f.Close();return nil,e}
 return f,nil
}

// Only abandoned private staging names under the exclusive role lock.
func recoverTemps(root,prefix string)error{
 f,e:=os.Open(root);if e!=nil{return e};defer f.Close()
 for{
  entries,x:=f.ReadDir(128)
  for _,entry:=range entries{
   if !strings.HasPrefix(entry.Name(),prefix){continue}
   if !entry.Type().IsRegular(){return custody.ErrConflict}
   if e=os.Remove(filepath.Join(root,entry.Name()));e!=nil{return e}
  }
  if errors.Is(x,io.EOF){break};if x!=nil{return x}
 }
 return f.Sync()
}

type stats struct{ done,skipped,waiting,failed,cleaned int }
type job func(context.Context,string)(string,error)
type scan func(context.Context,func(string)error)error
func feedScan(root string)scan{
 return func(ctx context.Context,visit func(string)error)error{
  return custody.VisitCompletions(ctx,root,func(c custody.Completion)error{return visit(c.Key)})
 }
}

func pass(ctx context.Context,c config,discover scan,work job,root string,role sensoringest.FeedRole)(stats,error){
 var s stats
 // Until the receiver completion-marker crash window is resolved, the
 // runtime must not automatically reclaim proof files. Explicit test-only
 // library reclamation remains covered by the existing acceptance tests.
 _=root
 _=role
 e:=discover(ctx,func(key string)error{
  if e:=ctx.Err();e!=nil{return e}
  _,complete,e:=sensoringest.ReadTieredCleanupPins(c.ready,key)
  if e!=nil{s.failed++;log.Printf("PATHFINDER_ARCHIVE_ITEM_FAILED role=%s key=%s error=%v",c.role,key,e);return nil}
  if complete{s.skipped++;return nil}
  child,cancel:=context.WithTimeout(ctx,c.timeout)
  outcome,e:=work(child,key)
  cancel()
  if e!=nil{
   if errors.Is(e,os.ErrNotExist){
    if _,done,x:=sensoringest.ReadTieredCleanupPins(c.ready,key);x==nil&&done{s.skipped++;return nil}
   }
   s.failed++;log.Printf("PATHFINDER_ARCHIVE_ITEM_FAILED role=%s key=%s error=%v",c.role,key,e);return nil
  }
  switch outcome{case "done":s.done++;case "skip":s.skipped++;case "wait":s.waiting++;default:return custody.ErrConflict}
  return nil
 })
 return s,e
}

func run()error{
 var c config
 flag.StringVar(&c.role,"role","","writer, verifier or catalog")
 flag.StringVar(&c.ready,"ready","","read-only receiver READY root")
 flag.StringVar(&c.cold,"cold","","cold archive root (writer RW; others RO)")
 flag.StringVar(&c.feed,"completion","","writer completion root")
 flag.StringVar(&c.proof,"proof","","independent verifier proof root")
 flag.StringVar(&c.ack,"ack","","catalog acknowledgment root")
 flag.StringVar(&c.state,"state","","private role-state directory mode 0700")
 flag.StringVar(&c.zstd,"zstd","/usr/bin/zstd","trusted absolute codec executable")
 flag.StringVar(&c.database,"database","","expected dedicated catalog database; pgx settings from environment")
 flag.IntVar(&c.level,"compression-level",8,"Zstandard compression level 1-22")
 flag.Uint64Var(&c.reserve,"min-free-bytes",0,"required nonzero cold reserve for writer")
 flag.DurationVar(&c.interval,"interval",time.Second,"reconciliation interval")
 flag.DurationVar(&c.timeout,"item-timeout",5*time.Minute,"per-original processing deadline")
 flag.BoolVar(&c.once,"once",false,"one reconciliation pass for development acceptance")
 flag.Parse()
 if flag.NArg()!=0||os.Geteuid()==0{return errors.New("non-root role identity required; no positional arguments")}
 if c.interval<250*time.Millisecond||c.interval>time.Minute||c.timeout<time.Second||c.timeout>30*time.Minute{return errors.New("invalid runtime timing bounds")}
 if e:=roots(c);e!=nil{return e}
 l,e:=lockRole(c.state);if e!=nil{return e};defer l.Close()
 ctx,cancel:=signal.NotifyContext(context.Background(),syscall.SIGINT,syscall.SIGTERM);defer cancel()
 var discover scan
 var work job
 var output string
 var role sensoringest.FeedRole
 var db *pgx.Conn
 var dbcfg *pgx.ConnConfig
 defer func(){if db!=nil{closeCtx,done:=context.WithTimeout(context.Background(),5*time.Second);defer done();db.Close(closeCtx)}}()
 switch c.role{
 case "writer":
  s,e:=custody.Open(custody.Config{Root:c.cold,ReadyRoot:c.ready,CompletionRoot:c.feed,ZstdPath:c.zstd,Level:c.level,MinFreeBytes:c.reserve});if e!=nil{return e};defer s.Close()
  output,role=c.feed,sensoringest.WriterFeed
  discover=func(ctx context.Context,visit func(string)error)error{return custody.VisitReadyKeys(ctx,c.ready,visit)}
  work=func(ctx context.Context,key string)(string,error){
   ok,e:=s.Published(key);if e!=nil{return "",e};if ok{return "skip",nil}
   _,_,e=s.ArchiveAndPublish(ctx,c.ready,key);return "done",e
  }
 case "verifier":
  v,e:=custody.OpenVerifier(custody.VerifierConfig{ArchiveRoot:c.cold,ReadyRoot:c.ready,ProofRoot:c.proof,ZstdPath:c.zstd});if e!=nil{return e}
  if e=recoverTemps(c.proof,".pending-proof-");e!=nil{return e}
  output,role=c.proof,sensoringest.ArchiveVerifierFeed
  discover=feedScan(c.feed)
  work=func(ctx context.Context,key string)(string,error){
   ok,e:=v.AlreadyVerified(c.feed,key);if e!=nil{return "",e};if ok{return "skip",nil}
   _,e=v.VerifyPublished(ctx,c.feed,key);return "done",e
  }
 case "catalog":
  if c.database==""||c.database=="postgres"||c.database=="template0"||c.database=="template1"{return errors.New("explicit dedicated catalog database required")}
  dbcfg,e=pgx.ParseConfig("");if e!=nil{return errors.New("invalid catalog connection environment")}
  if dbcfg.Database!=c.database{return errors.New("catalog database does not match expected database")}
  if e=recoverTemps(c.ack,".pending-catalog-");e!=nil{return e}
  output,role=c.ack,sensoringest.CatalogFeed
  discover=feedScan(c.feed)
  work=func(ctx context.Context,key string)(string,error){
   if _,e:=os.Lstat(filepath.Join(c.proof,key+custody.ProofSuffix));errors.Is(e,os.ErrNotExist){return "wait",nil}else if e!=nil{return "",e}
   if db==nil||db.IsClosed(){
    var e error
    db,e=pgx.ConnectConfig(ctx,dbcfg.Copy());if e!=nil{return "",errors.New("catalog database connection failed")}
   }
   consumer,e:=catalog.New(catalog.Config{ArchiveRoot:c.cold,CompletionRoot:c.feed,ProofRoot:c.proof,AckRoot:c.ack},db);if e!=nil{return "",e}
   ok,e:=consumer.AlreadyRegistered(key);if e!=nil{return "",e};if ok{return "skip",nil}
   _,e=consumer.Register(ctx,key);return "done",e
  }
 }
 log.Printf("PATHFINDER_ARCHIVE_STARTED role=%s interval=%s item_timeout=%s",c.role,c.interval,c.timeout)
 for{
  s,e:=pass(ctx,c,discover,work,output,role)
  if ctx.Err()!=nil{return nil}
  if s.done+s.failed+s.cleaned>0||e!=nil||c.once{log.Printf("PATHFINDER_ARCHIVE_PASS role=%s done=%d skipped=%d waiting=%d failed=%d reclaimed=%d error=%v",c.role,s.done,s.skipped,s.waiting,s.failed,s.cleaned,e)}
  if c.once{
   if e!=nil{return e};if s.failed>0{return errors.New("archive pass contained failures")};return nil
  }
  timer:=time.NewTimer(c.interval)
  select{case <-ctx.Done():timer.Stop();return nil;case <-timer.C:}
 }
}
