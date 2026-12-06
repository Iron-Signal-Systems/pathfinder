// pathfinder-optic-hostsample runs on the FreeBSD host, independently of
// the unprivileged jail service. It never changes ZFS or RACCT controls.
package main

import (
 "context"
 "crypto/ed25519"
 "encoding/hex"
 "errors"
 "flag"
 "fmt"
 "io"
 "os"
 "os/signal"
 "strings"
 "syscall"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/config"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/hostsample"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/resourcewire"
)

func main(){if e:=run();e!=nil{fmt.Fprintln(os.Stderr,"OPTIC_HOST:",e);os.Exit(1)}}
func keyFile(path string)(ed25519.PrivateKey,error){
 st,e:=os.Lstat(path);if e!=nil{return nil,e}
 if !st.Mode().IsRegular()||st.Mode().Perm()!=0600||st.Size()>129{return nil,errors.New("invalid private signing key file")}
 f,e:=os.Open(path);if e!=nil{return nil,e};defer f.Close()
 data,e:=io.ReadAll(io.LimitReader(f,130));if e!=nil{return nil,e}
 raw,e:=hex.DecodeString(strings.TrimSpace(string(data)));if e!=nil||len(raw)!=ed25519.SeedSize{return nil,errors.New("expected Ed25519 seed in hex")}
 return ed25519.NewKeyFromSeed(raw),nil
}
func run()error{
 foundation:=flag.String("foundation","","foundation JSON path")
 parent:=flag.String("parent","","OPTIC parent ZFS dataset")
 jail:=flag.String("jail","pathfinder-optic","OPTIC jail identity")
 dir:=flag.String("sample-dir","","host-owned publication directory")
 scope:=flag.String("scope","","deployment scope")
 keyPath:=flag.String("key-file","","host-only Ed25519 seed file")
 interval:=flag.Duration("interval",5*time.Second,"sampling interval")
 timeout:=flag.Duration("timeout",3*time.Second,"sampling deadline")
 flag.Parse()
 if flag.NArg()!=0||*foundation==""||*parent==""||*dir==""||*scope==""||*keyPath==""||*interval<time.Second||*interval>time.Minute||*timeout<=0||*timeout>*interval{return errors.New("invalid host publisher configuration")}
 f,e:=os.Open(*foundation);if e!=nil{return e};c,e:=config.Decode(f);f.Close();if e!=nil{return e}
 key,e:=keyFile(*keyPath);if e!=nil{return e}
 // Validate the scope before starting a publication loop.
 for _,ch:=range *scope{if !(ch>='a'&&ch<='z'||ch>='A'&&ch<='Z'||ch>='0'&&ch<='9'||ch=='_'||ch=='.'||ch=='-'){return errors.New("invalid scope")}}
 s,e:=hostsample.New(hostsample.Config{Pool:c.Storage.PoolName,Parent:*parent,Jail:*jail,ParentQuota:c.Storage.QuotaGiB<<30,StagingQuota:c.Storage.StagingGiB<<30,ArtifactQuota:c.Storage.ArtifactsGiB<<30,DatabaseQuota:c.Storage.DatabaseGiB<<30,MemoryBytes:c.Resources.MemoryMiB<<20,PoolReserve:c.Storage.RecoveryGiB<<30,HostCPUPercent:c.Resources.HostCPUPercent,RequireRacct:c.Resources.RequireRacct,Timeout:*timeout,MaxCPUInterval:3*(*interval)});if e!=nil{return e}
 ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop()
 tick:=time.NewTicker(*interval);defer tick.Stop()
 for{
  if ctx.Err()!=nil{return nil}
  if e=resourcewire.PublishSample(ctx,s,*dir,*scope,key);e!=nil{fmt.Fprintln(os.Stderr,"OPTIC_HOST_SAMPLE=UNAVAILABLE")}
  select{case <-ctx.Done():return nil;case <-tick.C:}
 }
}
