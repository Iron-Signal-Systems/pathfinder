//go:build freebsd || linux

package main

import (
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "flag"
 "fmt"
 "io"
 "log"
 "os"
 "os/signal"
 "path/filepath"
 "syscall"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/correlation/go/runtime"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/correlation/go/scheduler"
 "github.com/jackc/pgx/v5"
)

type fileConfig struct{
 CatalogDSN string `json:"catalog_dsn"`
 TargetDSN string `json:"target_dsn"`
 ArchiveRoot string `json:"archive_root"`
 ReadyRoot string `json:"ready_root"`
 Zstd string `json:"zstd"`
 Workers int `json:"workers"`
 DisableStageAnalysis bool `json:"disable_stage_analysis"`
 MaxKeys int `json:"max_relationship_keys"`
 DiscoveryIdle int `json:"discovery_idle_ms"`
 ProjectionIdle int `json:"projection_idle_ms"`
 JobTimeout int `json:"job_timeout_seconds"`
}

func load(path string)(runtime.Config,error){
 cfg:=runtime.DefaultConfig()
 if !filepath.IsAbs(path)||filepath.Clean(path)!=path{return cfg,errors.New("canonical config path required")}
 resolved,e:=filepath.EvalSymlinks(path);if e!=nil||resolved!=path{return cfg,errors.New("config path must not contain symlinks")}
 fd,e:=syscall.Open(path,syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK,0);if e!=nil{return cfg,e}
 f:=os.NewFile(uintptr(fd),path);defer f.Close()
 info,e:=f.Stat();if e!=nil{return cfg,e}
 st,ok:=info.Sys().(*syscall.Stat_t)
 if !ok||st.Uid!=0||!info.Mode().IsRegular()||(info.Mode().Perm()!=0440&&info.Mode().Perm()!=0640)||info.Size()<1||info.Size()>16384{return cfg,errors.New("config must be root-owned, regular, 0440 or 0640, at most 16 KiB")}
 b,e:=io.ReadAll(io.LimitReader(f,16385));if e!=nil||len(b)>16384{return cfg,errors.New("config read failed")}
 x:=fileConfig{Workers:cfg.Workers,MaxKeys:cfg.MaxKeys,DiscoveryIdle:int(cfg.DiscoveryIdle.Milliseconds()),ProjectionIdle:int(cfg.ProjectionIdle.Milliseconds()),JobTimeout:int(cfg.JobTimeout/time.Second)}
 d:=json.NewDecoder(bytes.NewReader(b));d.DisallowUnknownFields()
 if e=d.Decode(&x);e!=nil{return cfg,errors.New("invalid correlation config JSON")}
 var extra any;if e=d.Decode(&extra);e!=io.EOF{return cfg,errors.New("unexpected trailing config data")}
 if x.DiscoveryIdle<250||x.DiscoveryIdle>60000||x.ProjectionIdle<250||x.ProjectionIdle>60000||x.JobTimeout<1||x.JobTimeout>3600{return cfg,errors.New("invalid correlation timing")}
 for _,dsn:=range []string{x.CatalogDSN,x.TargetDSN}{
  if dsn==""{return cfg,errors.New("explicit database configuration required")}
  c,e:=pgx.ParseConfig(dsn);if e!=nil||c.Database==""||c.User==""{return cfg,errors.New("invalid database configuration")}
 }
 cfg.CatalogDSN,cfg.TargetDSN=x.CatalogDSN,x.TargetDSN
 cfg.ArchiveRoot,cfg.ReadyRoot,cfg.Zstd=x.ArchiveRoot,x.ReadyRoot,x.Zstd
 cfg.Workers,cfg.MaxKeys=x.Workers,x.MaxKeys
 cfg.DisableStageAnalysis=x.DisableStageAnalysis
 cfg.DiscoveryIdle=time.Duration(x.DiscoveryIdle)*time.Millisecond
 cfg.ProjectionIdle=time.Duration(x.ProjectionIdle)*time.Millisecond
 cfg.JobTimeout=time.Duration(x.JobTimeout)*time.Second
 return cfg,nil
}
func main(){
 path:=flag.String("config","/usr/local/etc/pathfinder-correlation.json","root-controlled configuration")
 preflight:=flag.Bool("preflight",false,"read-only startup checks")
 flag.Parse()
 if flag.NArg()!=0||os.Geteuid()==0{log.Fatal("correlation must run as a dedicated non-root service identity")}
 cfg,e:=load(*path);if e!=nil{log.Fatal(e)}
 ctx,cancel:=signal.NotifyContext(context.Background(),syscall.SIGTERM,syscall.SIGINT);defer cancel()
 if *preflight{
  c,stop:=context.WithTimeout(ctx,30*time.Second);defer stop()
  if e=runtime.Preflight(c,cfg);e!=nil{log.Fatal("correlation preflight rejected: ",e)}
  fmt.Println("PATHFINDER_CORRELATION_PREFLIGHT PASS")
  return
 }
 started:=time.Now()
 cfg.Report=func(ev scheduler.Event){
  // No source record text, DSN or arbitrary error text in service logs.
  log.Printf("PATHFINDER_CORRELATION original=%d outcome=%s changed=%t error=%t elapsed_ns=%d",ev.ID,ev.Outcome,ev.Changed,ev.Err!=nil,time.Since(started).Nanoseconds())
 }
 log.Printf("PATHFINDER_CORRELATION_START workers=%d max_keys=%d stage_analysis=%t",cfg.Workers,cfg.MaxKeys,!cfg.DisableStageAnalysis)
 if e=runtime.Run(ctx,cfg);e!=nil{log.Fatal("PATHFINDER_CORRELATION_STOP runtime failed; inspect database and custody status")}
 log.Print("PATHFINDER_CORRELATION_STOP clean")
}
