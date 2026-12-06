//go:build freebsd || linux

// Package runtime coordinates the independent discovery and projection loops.
// It owns persistent database connections; no SoR connection is configured.
package runtime

import (
 "context"
 "errors"
 "fmt"
 "os"
 "path/filepath"
 "syscall"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/archive/go/custody"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/correlation/go/discovery"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/correlation/go/projection"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/correlation/go/scheduler"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/correlation/go/source"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/jackc/pgx/v5"
)

type Config struct{
 CatalogDSN,TargetDSN string
 ArchiveRoot,ReadyRoot,Zstd string
 Workers,MaxKeys int
 DisableStageAnalysis bool // controlled planner option; default retains RP3 behavior
 DiscoveryIdle,ProjectionIdle,JobTimeout time.Duration
 Report func(scheduler.Event)
}
func DefaultConfig()Config{
 return Config{Workers:scheduler.DefaultWorkers,MaxKeys:projection.DefaultMaxKeys,DiscoveryIdle:discovery.IdleInterval,ProjectionIdle:scheduler.DefaultIdle,JobTimeout:10*time.Minute}
}
func classify(e error)string{
 switch{
 case errors.Is(e,custody.ErrConflict),errors.Is(e,sensoringest.ErrCustodyCorrupt),errors.Is(e,sensoringest.ErrInvalidBatch):return "conflict"
 case errors.Is(e,os.ErrNotExist):return "unavailable"
 default:return "retryable_error"
 }
}

// Run verifies the catalog cursor before dispatching pending originals.
// Discovery and projection independently progress thereafter. A failure in
// either loop cancels the other; persisted pending rows survive restart.
// DSNs must refer to separately provisioned least-privilege connections.
// Deployment validation of role grants and read-only mounts is separate.
func validate(ctx context.Context,cfg Config)error{
 if ctx==nil||cfg.CatalogDSN==""||cfg.TargetDSN==""||cfg.CatalogDSN==cfg.TargetDSN||cfg.Workers<1||cfg.Workers>scheduler.MaxWorkers||cfg.MaxKeys<1||cfg.MaxKeys>1000000||cfg.DiscoveryIdle<250*time.Millisecond||cfg.DiscoveryIdle>time.Minute||cfg.ProjectionIdle<250*time.Millisecond||cfg.ProjectionIdle>time.Minute||cfg.JobTimeout<time.Second||cfg.JobTimeout>time.Hour{return errors.New("invalid correlation runtime configuration")}
 if !filepath.IsAbs(cfg.Zstd)||filepath.Clean(cfg.Zstd)!=cfg.Zstd{return errors.New("canonical zstd executable required")}
 for _,root:=range []string{cfg.ArchiveRoot,cfg.ReadyRoot,filepath.Join(cfg.ReadyRoot,sensoringest.RetiredDirectory)}{
  var fs syscall.Statfs_t
  if e:=syscall.Statfs(root,&fs);e!=nil{return e}
  // ST_RDONLY on Linux and MNT_RDONLY on FreeBSD are bit 0.
  if fs.Flags&1==0{return errors.New("custody mount is not read-only")}
 }
 return nil
}

// Preflight opens no write transaction and does not advance discovery.
func Preflight(ctx context.Context,cfg Config)error{
 if e:=validate(ctx,cfg);e!=nil{return e}
 if _,e:=source.Open(cfg.ArchiveRoot,cfg.ReadyRoot,cfg.Zstd);e!=nil{return e}
 for _,item:=range []struct{dsn string;catalog bool}{{cfg.CatalogDSN,true},{cfg.TargetDSN,false}}{
  db,e:=pgx.Connect(ctx,item.dsn);if e!=nil{return errors.New("database connection failed")}
  e=CheckDB(ctx,db,item.catalog)
  closeCtx,cancel:=context.WithTimeout(context.Background(),5*time.Second);_ = db.Close(closeCtx);cancel()
  if e!=nil{return e}
 }
 return nil
}

func Run(ctx context.Context,cfg Config)error{
 if e:=validate(ctx,cfg);e!=nil{return e}
 reader,e:=source.Open(cfg.ArchiveRoot,cfg.ReadyRoot,cfg.Zstd);if e!=nil{return e}
 conns:=make([]*pgx.Conn,0,cfg.Workers+3)
 defer func(){for _,db:=range conns{c,cancel:=context.WithTimeout(context.Background(),5*time.Second);_ = db.Close(c);cancel()}}()
 connect:=func(dsn string)(*pgx.Conn,error){
  c,e:=pgx.Connect(ctx,dsn)
  if e==nil{conns=append(conns,c)}
  return c,e
 }
 src,e:=connect(cfg.CatalogDSN);if e!=nil{return fmt.Errorf("catalog connection: %w",e)}
 target,e:=connect(cfg.TargetDSN);if e!=nil{return fmt.Errorf("discovery target connection: %w",e)}
 dispatcher,e:=connect(cfg.TargetDSN);if e!=nil{return fmt.Errorf("dispatcher connection: %w",e)}
 workers:=make([]*pgx.Conn,0,cfg.Workers)
 for i:=0;i<cfg.Workers;i++{w,e:=connect(cfg.TargetDSN);if e!=nil{return fmt.Errorf("projection connection: %w",e)};workers=append(workers,w)}
 if e=CheckDB(ctx,src,true);e!=nil{return e}
 for _,db:=range conns[1:]{if e=CheckDB(ctx,db,false);e!=nil{return e}}
 if _,e=discovery.Poll(ctx,src,target);e!=nil{return fmt.Errorf("initial discovery: %w",e)}
 run,cancel:=context.WithCancel(ctx);defer cancel()
 wake:=make(chan struct{},1)
 outcomes:=make(chan error,2)
 go func(){
  outcomes<-discovery.Run(run,cfg.DiscoveryIdle,func(c context.Context)(int,error){
   r,e:=discovery.Poll(c,src,target)
   if e==nil&&r.Staged>0{select{case wake<-struct{}{}:default:}}
   return r.Staged,e
  })
 }()
 go func(){
  outcomes<-scheduler.Run(run,dispatcher,workers,scheduler.Config{Idle:cfg.ProjectionIdle,JobTimeout:cfg.JobTimeout,Wake:wake,Report:cfg.Report,Classify:classify},func(c context.Context,db *pgx.Conn,id int64,pin []byte)(bool,bool,error){
   return reader.ProjectOriginalWithStageAnalysis(c,db,id,pin,cfg.MaxKeys,!cfg.DisableStageAnalysis)
  })
 }()
 first:=<-outcomes;cancel();second:=<-outcomes
 if first!=nil{return first};return second
}
