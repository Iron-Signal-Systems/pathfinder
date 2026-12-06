// Offline RP1-to-RP2 archive conversion; no database or service access.
package main
import (
 "context"
 "flag"
 "fmt"
 "os"
 "os/signal"
 "syscall"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorc1"
)
func main(){
 source:=flag.String("source","","absolute sealed RP1 source")
 dest:=flag.String("destination","","new output directory")
 roster:=flag.String("roster","","pinned RP1 roster JSON")
 pin:=flag.String("roster-sha256","","RP1 roster SHA256")
 workers:=flag.Int("workers",2,"conversion workers 1..8")
 files:=flag.Int("expect-files",0,"required source file count")
 batches:=flag.Int("expect-batches",0,"required source batch count")
 records:=flag.Int64("expect-records",0,"required source record count")
 flag.Parse()
 if flag.NArg()!=0||*files<1||*batches<1||*records<1{fail(fmt.Errorf("exact expected source totals required"))}
 r,err:=sensorc1.LoadLocalFrozenRoster(*roster,*pin);if err!=nil{fail(err)}
 if r.Files!=*files||r.Batches!=*batches||r.Records!=*records{fail(fmt.Errorf("source roster totals differ"))}
 ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop()
 report,err:=sensorc1.ConvertRP2Archive(ctx,*source,*dest,r,*workers,func(s sensorc1.RP2SegmentStats){
  fmt.Printf("RP2_SEGMENT path=%q records=%d v5_stored=%d v6_stored=%d\n",s.Path,s.Records,s.SourceStoredBytes,s.TargetStoredBytes)
 });if err!=nil{fail(err)}
 fmt.Printf("RP2_CONVERSION_PASS files=%d batches=%d records=%d manifest=%s destination=%q sql_writes=0 services_changed=0\n",report.Files,report.Batches,report.Records,report.TargetManifest,*dest)
}
func fail(err error){fmt.Fprintln(os.Stderr,"RP2_CONVERSION_FAILED:",err);os.Exit(1)}
