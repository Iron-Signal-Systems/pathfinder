// pathfinder-c1-frozen-check exercises the ingest preparation path against
// a read-only frozen UDM-Pro archive. No receiver, PostgreSQL or RAM writes.
package main

import (
    "flag"
    "context"
    "encoding/json"
    "os/signal"
    "fmt"
    "io"
    "os"
    "runtime"
    "sort"
    "syscall"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorc1"
    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
)

func main(){
    if err:=run(os.Args[1:],os.Stdout);err!=nil{
        fmt.Fprintln(os.Stderr,"PATHFINDER C1 FROZEN CHECK FAIL:",err)
        os.Exit(1)
    }
}
func run(args []string,output io.Writer)error{
    flags:=flag.NewFlagSet("pathfinder-c1-frozen-check",flag.ContinueOnError)
    flags.SetOutput(io.Discard)
    root:=flags.String("root","","absolute frozen source-archive path (read-only)")
    sensorID:=flags.String("sensor-id","","verified sensor name; no authentication here")
    sensorUUID:=flags.String("sensor-uuid","","existing registered sensor UUID; never generate replacement")
    rosterMode:=flags.Bool("development-roster",false,"emit source-only development roster JSON, no projection or database writes")
    rosterWorkers:=flags.Int("roster-workers",8,"development roster readers 1..8")
    expectedFiles:=flags.Int("expect-files",0,"expected source JSONL segment count; 0 disables")
    expectedRecords:=flags.Int64("expect-records",0,"expected source record count; 0 disables")
    if err:=flags.Parse(args);err!=nil{return err}
    if flags.NArg()!=0{return fmt.Errorf("unexpected positional arguments")}
    if *root==""||*sensorID==""||*sensorUUID=="" {
        return fmt.Errorf("-root, -sensor-id and -sensor-uuid are required")
    }
    if *expectedFiles<0||*expectedRecords<0{return fmt.Errorf("negative expected counts forbidden")}
    if *rosterMode{
        ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop()
        r,err:=sensorc1.BuildDevelopmentFrozenRoster(ctx,*root,*sensorID,*sensorUUID,*rosterWorkers,func(s sensorc1.LocalFrozenSegment){
            fmt.Fprintf(os.Stderr,"C1_ROSTER_SEGMENT records=%d batches=%d path=%q\n",s.Records,len(s.Batches),s.RelativePath)
        })
        if err!=nil{return err}
        if *expectedFiles>0&&r.Files!=*expectedFiles{return fmt.Errorf("source files=%d expected=%d",r.Files,*expectedFiles)}
        if *expectedRecords>0&&r.Records!=*expectedRecords{return fmt.Errorf("source records=%d expected=%d",r.Records,*expectedRecords)}
        raw,err:=json.Marshal(r);if err!=nil{return err}
        if len(raw)+1>sensorc1.LocalRosterMaxBytes{return fmt.Errorf("development roster exceeds load limit")}
        if _,err=fmt.Fprintln(output,string(raw));err!=nil{return err}
        fmt.Fprintf(os.Stderr,"C1_DEVELOPMENT_ROSTER_PASS files=%d batches=%d records=%d manifest=%s source_only=true canonical_accepted=false\n",r.Files,r.Batches,r.Records,r.ManifestSHA256)
        return nil
    }
    began:=time.Now()
    summary,err:=sensorc1.ReplayFrozen(*root,*sensorID,*sensorUUID,func(p sensorc1.Prepared)error{
        // The replay reader already validated and reprojected original data.
        // This callback never publishes RAM or runs SQL.
        if p.Evidence==nil || p.Evidence.Count==0{return fmt.Errorf("empty prepared evidence")}
        return nil
    })
    if err!=nil{return err}
    if *expectedFiles>0&&summary.Files!=*expectedFiles{
        return fmt.Errorf("frozen source files=%d expected=%d",summary.Files,*expectedFiles)
    }
    if *expectedRecords>0&&summary.Records!=*expectedRecords{
        return fmt.Errorf("frozen source records=%d expected=%d",summary.Records,*expectedRecords)
    }
    sec:=time.Since(began).Seconds()
    var mem runtime.MemStats
    runtime.ReadMemStats(&mem)
    var usage syscall.Rusage
    if err:=syscall.Getrusage(syscall.RUSAGE_SELF,&usage);err!=nil{
        return fmt.Errorf("process CPU accounting unavailable: %w",err)
    }
    cpuUser:=float64(usage.Utime.Sec)+float64(usage.Utime.Usec)/1e6
    cpuSystem:=float64(usage.Stime.Sec)+float64(usage.Stime.Usec)/1e6
    rate:=float64(0)
    if sec>0{rate=float64(summary.Records)/sec}
    fmt.Fprintf(output,"PATHFINDER_C1_FROZEN_PREP_PASS files=%d batches=%d records=%d elapsed_seconds=%.3f records_per_sec=%.1f db_writes=0 receiver_changes=0\n",
        summary.Files,summary.Batches,summary.Records,sec,rate)
    fmt.Fprintf(output,"FROZEN_PREP_RESOURCE_METRICS cpu_user_seconds=%.3f cpu_system_seconds=%.3f heap_alloc_mib=%.2f total_go_alloc_mib=%.2f gc_cycles=%d mem_metric_type=process_snapshot receiver_changes=0 sql_writes=0\n",
        cpuUser,cpuSystem,float64(mem.HeapAlloc)/(1<<20),float64(mem.TotalAlloc)/(1<<20),mem.NumGC)
    names:=make([]string,0,len(summary.StoredSHA256))
    for name:=range summary.StoredSHA256{names=append(names,name)}
    sort.Strings(names)
    fingerprint,err:=sensorc1.FrozenArchiveFingerprint(summary)
    if err!=nil{return err}
    for _,name:=range names {
        fmt.Fprintf(output,"FROZEN_SOURCE_FILE path=%q stored_sha256=%s\n",name,summary.StoredSHA256[name])
    }
    fmt.Fprintf(output,"FROZEN_SOURCE_MANIFEST_SHA256 value=%s files=%d identity_scope=source_archive\n",
        fingerprint,len(names))
    for _,stream:=range []sensoringest.Stream{
        sensoringest.Observations,sensoringest.Conntrack,
        sensoringest.Identity,sensoringest.Health,
    }{
        fmt.Fprintf(output,"FROZEN_STREAM %s records=%d\n",stream,summary.ByStream[stream])
    }
    return nil
}
