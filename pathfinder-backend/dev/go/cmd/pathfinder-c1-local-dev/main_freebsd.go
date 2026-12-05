//go:build freebsd && pathfinder_c1_dev

// One-jail C1 historical replay. Writer and B are separate invocations of
// the SAME executable, with different Unix identities and SQL roles.
package main

import (
    "bytes"
    "context"
    "encoding/json"
    "errors"
    "flag"
    "fmt"
    "os"
    "os/signal"
    "sort"
    "os/user"
    "path/filepath"
    "syscall"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorc1"
    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
)

func main(){
    if err:=run();err!=nil{
        fmt.Fprintln(os.Stderr,"PATHFINDER_C1_LOCAL_STOP:",err)
        os.Exit(1)
    }
}

func run()error{
    f:=flag.NewFlagSet("pathfinder-c1-local-dev",flag.ContinueOnError)
    mode:=f.String("mode","","receiver-replay, writer or verifier")
    root:=f.String("frozen-root","","read-only nullfs frozen archive (receiver-replay or legacy only)")
    readyDir:=f.String("ready-dir","","receiver-owned READY directory; read-only nullfs for writer/B")
    feedbackPath:=f.String("receiver-feedback","","optional root-published advisory receiver backlog file")
    rosterPath:=f.String("roster","","root-owned accepted original batch roster")
    rosterSHA:=f.String("roster-sha256","","independent roster SHA-256")
    manifest:=f.String("expect-manifest-sha256","","accepted original file manifest SHA-256")
    sensor:=f.String("sensor-id","","registered sensor key")
    uuid:=f.String("sensor-uuid","","registered sensor UUID")
    files:=f.Int("expect-files",0,"exact original files")
    batches:=f.Int("expect-batches",0,"exact original batches")
    records:=f.Int64("expect-records",0,"exact original records")
    socket:=f.String("postgres-socket","","local PostgreSQL Unix socket directory")
    role:=f.String("postgres-role","","explicit peer-authenticated SQL role matching OS user")
    readers:=f.Int("reader-workers",0,"adaptive segment reader ceiling 1..32; receiver default 8, other modes 16")
    preparers:=f.Int("preparation-workers",0,"adaptive preparation ceiling 1..32; default 16")
    workers:=f.Int("sql-workers",0,"adaptive SQL ceiling 1..32; default 16")
    minWorkers:=f.Int("sql-workers-min",0,"minimum SQL workers; default 1")
    slots:=f.Int("queue-per-family",4,"writer queue slots per family 1..16")
    bulkRecords:=f.Int("bulk-group-records",0,"writer-only bulk group target 1..250000; zero selects original path")
    bProof:=f.String("b-proof","exact","verifier proof: exact audit or commit-ready relational")
    poll:=f.Duration("poll",100*time.Millisecond,"B completion wait interval")
    maxWait:=f.Duration("max-wait-per-batch",15*time.Minute,"B per-batch wait limit")
    if err:=f.Parse(os.Args[1:]);err!=nil{return err}
    if (*bProof!="exact"&&*bProof!="relational")||(*mode=="writer"&&*bProof!="exact"){return errors.New("invalid verifier proof mode")}
    if f.NArg()!=0||(*mode!="writer"&&*mode!="verifier"&&*mode!="receiver-replay")||
        *sensor==""||*uuid==""||*manifest==""||*files<1||*batches<1||*records<1||
        !filepath.IsAbs(*rosterPath)||(*mode!="receiver-replay"&&(*role==""||*socket=="")){
        return errors.New("explicit mode, source identities/counts, immutable roster and local SQL role required")
    }
    if *feedbackPath!=""&&(*mode!="receiver-replay"||!filepath.IsAbs(*feedbackPath)){return errors.New("receiver feedback requires receiver-replay and absolute path")}
    if *readyDir!=""&&!filepath.IsAbs(*readyDir){return errors.New("absolute READY path required")}
    if *mode=="receiver-replay"{
        if !filepath.IsAbs(*root)||*readyDir==""||*role!=""||*socket!=""||*bulkRecords!=0{return errors.New("receiver replay requires archive and READY paths, no SQL settings")}
    }else if *readyDir!=""{
        if *root!=""||(*mode=="verifier"&&*bProof!="relational"){return errors.New("READY mode forbids archive access and requires relational B")}
    }else if !filepath.IsAbs(*root){return errors.New("legacy archive path required")}
    const ceiling=32
    readerDefault:=16
    if *mode=="receiver-replay"{readerDefault=8}
    if *readers==0{*readers=readerDefault};if *preparers==0{*preparers=16};if *workers==0{*workers=16};if *minWorkers==0{*minWorkers=1}
    if *readers<1||*readers>ceiling{return fmt.Errorf("reader ceiling must be within 1..%d",ceiling)}
    if *preparers<1||*preparers>ceiling{return fmt.Errorf("preparation ceiling must be within 1..%d",ceiling)}
    if *mode=="writer"&&(*minWorkers<1||*workers<*minWorkers||*workers>ceiling){return errors.New("writer SQL bounds must be within 1..32")}
    if *mode=="verifier"&&(*minWorkers<1||*workers<*minWorkers||*workers>ceiling){return errors.New("verifier SQL bounds must be within 1..32")}
    if *bulkRecords<0||*bulkRecords>250000||(*mode=="verifier"&&*bulkRecords!=0){return errors.New("invalid writer-only bulk group target")}
    if os.Geteuid()==0{return errors.New("refuse root execution")}
    u,err:=user.LookupId(fmt.Sprint(os.Geteuid()));if err!=nil{return err}
    if *mode!="receiver-replay"&&u.Username!=*role{return errors.New("OS and SQL role must match")}
    wantRole:="pf-c1-sor"
    if *mode=="verifier"{wantRole="pf-c1-verifier"}
    if *mode=="receiver-replay"{
        if u.Username!="pf-c1-receiver"||os.Getenv("PATHFINDER_C1_SQL_CLONE_APPROVED")!=""{return errors.New("receiver replay requires dedicated non-SQL receiver identity")}
        if err:=requireRO(*root);err!=nil{return err}
    }else{
        if *role!=wantRole{return errors.New("incorrect development role for selected mode")}
        source:=*root;if *readyDir!=""{source=*readyDir}
        if err:=requireRO(source);err!=nil{return err}
    }
    info,err:=os.Lstat(*rosterPath);if err!=nil{return err}
    st,ok:=info.Sys().(*syscall.Stat_t)
    if !ok||st.Uid!=0||!info.Mode().IsRegular()||info.Mode().Perm()&0222!=0{
        return errors.New("roster must be a root-owned read-only regular file")
    }
    r,err:=sensorc1.LoadLocalFrozenRoster(*rosterPath,*rosterSHA);if err!=nil{return err}
    if r.SensorID!=*sensor||r.SensorUUID!=*uuid||r.ManifestSHA256!=*manifest||
        r.Files!=*files||r.Batches!=*batches||r.Records!=*records{
        return errors.New("accepted roster differs from explicit source pins")
    }
    ctx,stop:=signal.NotifyContext(context.Background(),syscall.SIGTERM,syscall.SIGINT)
    defer stop()
    if *mode=="receiver-replay"{
        store,err:=sensoringest.OpenReadyCustody(*readyDir);if err!=nil{return err}
        began:=time.Now()
        resourceStart:=localProcessUsage()
        var lastProgress time.Time
        var n,b int64
        summary,err:=sensorc1.ReplayFrozenToReceiver(ctx,*root,r,*manifest,store,*readers,func(receipt sensoringest.CustodyReceipt){
            n+=int64(receipt.RecordCount);b++
            now:=time.Now()
            // The receiver serializes callbacks under its accounting lock.
            // Coalesce diagnostics, never custody publication or counters.
            if now.Sub(lastProgress)>=time.Second||n==r.Records{
                fmt.Printf("PATHFINDER_C1_RECEIVER_READY_PROGRESS batches=%d records=%d elapsed_seconds=%.6f\n",b,n,now.Sub(began).Seconds())
                lastProgress=now
            }
        },*feedbackPath)
        if err!=nil{return err}
        printSourceMetrics("receiver",summary)
        printProcessUsage("receiver",resourceStart,summary.Records)
        fmt.Printf("PATHFINDER_C1_RECEIVER_READY_PASS files=%d batches=%d records=%d elapsed_seconds=%.6f readers=%d SQL_writes=0 canonical_accepted=false\n",summary.Files,summary.Batches,summary.Records,time.Since(began).Seconds(),summary.LocalReaderWorkers)
        return nil
    }
    if *mode=="writer"{
        approval:=os.Getenv("PATHFINDER_C1_SQL_CLONE_APPROVED")
        if approval!=sensorc1.CloneWriteAuthorization{return errors.New("explicit isolated clone approval missing")}
        actualReaders,actualPreparers:=*readers,*preparers
        if *readyDir!=""{actualReaders,actualPreparers=0,0}
        fmt.Printf("PATHFINDER_C1_LOCAL_WRITER_START files=%d batches=%d records=%d reader_workers=%d preparation_workers_max=%d sql_workers_min=%d sql_workers_max=%d roster_sha256=%s\n",
            r.Files,r.Batches,r.Records,actualReaders,actualPreparers,*minWorkers,*workers,*rosterSHA)
        fmt.Printf("PATHFINDER_C1_LOCAL_WRITER_BULK_CONFIG group_records=%d\n",*bulkRecords)
        resourceStart:=localProcessUsage()
        opts:=sensorc1.LocalPoolOptions{MinWorkers:*minWorkers,MaxWorkers:*workers,QueuePerFamily:*slots,PreparationWorkers:*preparers,BulkGroupRecords:*bulkRecords}
        var summary sensorc1.FrozenSummary
        var m sensorc1.LocalPoolMetrics
        if *readyDir!=""{
            fmt.Println("PATHFINDER_C1_LOCAL_WRITER_SOURCE mode=receiver_ready decompression=0")
            fmt.Printf("PATHFINDER_C1_LOCAL_A_UNIFIED workers=%d..%d preparation_pool=0 projected_handoff=0\n",*minWorkers,*workers)
            summary,m,err=sensorc1.RunLocalReceiverWriter(ctx,*readyDir,r,*manifest,*socket,*role,approval,*maxWait,opts)
        }else{
            summary,m,err=sensorc1.RunLocalFrozenWriter(ctx,*root,r,*manifest,*socket,*role,approval,*readers,opts)
        }
        var committed,replayed,committedBatches,replayedBatches,evidence,copyCalls int64
        for _,name:=range []string{"observations","conntrack","identity","health"}{
            x:=m.Families[name]
            committed+=x.CommittedRecords;replayed+=x.ReplayedRecords
            committedBatches+=x.CommittedBatches;replayedBatches+=x.ReplayedBatches
            evidence+=x.EvidenceRows;copyCalls+=x.CopyCalls
            fmt.Printf("PATHFINDER_C1_LOCAL_FAMILY family=%s admitted=%d committed=%d replayed=%d evidence_rows=%d copy_calls=%d peak_queue=%d blocked_admissions=%d blocked_admission_seconds=%.6f inspect_seconds=%.6f copy_seconds=%.6f commit_seconds=%.6f\n",
                name,x.AdmittedRecords,x.CommittedRecords,x.ReplayedRecords,x.EvidenceRows,x.CopyCalls,x.PeakQueued,x.BlockedAdmissions,x.BlockedAdmissionTime.Seconds(),x.InspectTime.Seconds(),x.CopyTime.Seconds(),x.CommitTime.Seconds())
        }
        if *bulkRecords>0{
            for _,name:=range []string{"observations","conntrack","identity","health"}{
                x:=m.Families[name]
                fmt.Printf("PATHFINDER_C1_LOCAL_BULK_FAMILY family=%s groups=%d sql_units=%d peak_group_records=%d peak_ready_units=%d\n",name,x.BulkGroups,x.BulkSQLUnits,x.PeakGroupRecords,x.PeakQueued)
                fmt.Printf("PATHFINDER_C1_LOCAL_BULK_PHASES family=%s transaction_seconds=%.6f metadata_seconds=%.6f completion_seconds=%.6f copy_estimate_bytes=%d durations=summed_worker_time\n",name,x.TransactionTime.Seconds(),x.MetadataTime.Seconds(),x.CompletionTime.Seconds(),x.CopyBytes)
                tables:=make([]string,0,len(x.CopyTables))
                for table:=range x.CopyTables{tables=append(tables,table)}
                sort.Strings(tables)
                for _,table:=range tables{
                    v:=x.CopyTables[table]
                    rate:=float64(0);if v.Time>0{rate=float64(v.Rows)/v.Time.Seconds()}
                    fmt.Printf("PATHFINDER_C1_LOCAL_COPY_TABLE table=%s rows=%d calls=%d estimated_bytes=%d worker_seconds=%.6f rows_per_worker_second=%.2f\n",table,v.Rows,v.Calls,v.Bytes,v.Time.Seconds(),rate)
                }
            }
            fmt.Printf("PATHFINDER_C1_LOCAL_BULK_CREDITS peak_records=%d peak_source_bytes=%d peak_projected_estimate_bytes=%d\n",m.BulkPeakRecords,m.BulkPeakSourceBytes,m.BulkPeakProjectedBytes)
        }
        if err!=nil{return err}
        if summary.Records!=r.Records||committed+replayed!=r.Records||committedBatches+replayedBatches!=int64(r.Batches){
            return errors.New("local writer reconciliation mismatch")
        }
        printSourceMetrics("writer",summary)
        printProcessUsage("writer",resourceStart,committed)
        fmt.Printf("PATHFINDER_C1_LOCAL_WRITER_WORKERS opened=%d peak=%d retired=%d peak_blocked_admissions=%d\n",m.WorkersOpened,m.PeakWorkers,m.WorkersRetired,m.PeakBlockedAdmissions)
        rate:=float64(0)
        if m.Elapsed>0{rate=float64(committed)/m.Elapsed.Seconds()}
        fmt.Printf("PATHFINDER_C1_LOCAL_WRITER_COMMITTED files=%d batches=%d records=%d new_records=%d replayed_records=%d evidence_rows=%d copy_calls=%d workers=%d elapsed_seconds=%.6f new_records_per_second=%.2f canonical_accepted=false independent_b_required=true\n",
            summary.Files,summary.Batches,summary.Records,committed,replayed,evidence,copyCalls,m.WorkersOpened,m.Elapsed.Seconds(),rate)
        return nil
    }
    if os.Getenv("PATHFINDER_C1_SQL_CLONE_APPROVED")!=""{return errors.New("B refuses writer approval environment")}
    actualReaders,actualPreparers:=*readers,*preparers
    if *bProof=="relational"{actualReaders,actualPreparers=0,0}
    fmt.Printf("PATHFINDER_C1_LOCAL_B_START files=%d batches=%d records=%d reader_workers=%d preparation_workers_max=%d sql_workers_min=%d sql_workers_max=%d roster_sha256=%s\n",r.Files,r.Batches,r.Records,actualReaders,actualPreparers,*minWorkers,*workers,*rosterSHA)
    resourceStart:=localProcessUsage()
    var lastBProgress time.Time
    progress:=func(p sensorc1.BVerificationProgress){
        // Both B implementations serialize their progress callbacks.
        now:=time.Now()
        if now.Sub(lastBProgress)>=time.Second||p.Records==p.ExpectedRecords{
            fmt.Printf("PATHFINDER_C1_LOCAL_B_PROGRESS batches=%d verified_records=%d target_records=%d elapsed_seconds=%.6f\n",p.Batches,p.Records,p.ExpectedRecords,p.Elapsed.Seconds())
            lastBProgress=now
        }
    }
    var result sensorc1.LocalBResult
    if *bProof=="relational"{
        fmt.Println("PATHFINDER_C1_LOCAL_B_PROOF mode=relational source=operator_pinned_roster decompression=0 projection=0 exact_field_audit=false")
        opts:=sensorc1.LocalReadyBOptions{MinSQLWorkers:*minWorkers,MaxSQLWorkers:*workers,MaxWait:*maxWait,ReceiverReadyDir:*readyDir}
        if os.Getenv("PATHFINDER_C1_B_EXPLAIN")=="1"{
            opts.Explain=func(table string,n int,plan string){
                var compact bytes.Buffer
                if json.Compact(&compact,[]byte(plan))==nil{
                    fmt.Printf("PATHFINDER_C1_LOCAL_B_PLAN table=%s records=%d plan=%s\n",table,n,compact.String())
                }
            }
        }
        result,err=sensorc1.RunLocalCommitReadyBAdaptive(ctx,*root,r,*manifest,*socket,*role,opts,progress)
    }else{
        fmt.Println("PATHFINDER_C1_LOCAL_B_PROOF mode=exact independent_source_replay=true")
        result,err=sensorc1.RunLocalFrozenB(ctx,*root,r,*manifest,*socket,*role,
            sensorc1.LocalBOptions{ReaderWorkers:*readers,PreparationWorkers:*preparers,MinSQLWorkers:*minWorkers,SQLWorkers:*workers,Poll:*poll,MaxWait:*maxWait},progress)
    }
    if err!=nil{return err}
    printSourceMetrics("verifier",result.Source)
    printProcessUsage("verifier",resourceStart,result.VerifiedRecords)
    fmt.Printf("PATHFINDER_C1_LOCAL_B_WORKERS opened=%d peak=%d retired=%d\n",result.WorkersOpened,result.PeakWorkers,result.WorkersRetired)
    if *bProof=="relational"{
        fmt.Printf("PATHFINDER_C1_LOCAL_B_RELATIONAL_PASS files=%d batches=%d records=%d elapsed_seconds=%.6f writes=0 canonical_accepted=false exact_field_audit=false\n",
            result.Source.Files,result.VerifiedBatches,result.VerifiedRecords,result.Elapsed.Seconds())
        return nil
    }
    fmt.Printf("PATHFINDER_C1_LOCAL_B_VERIFIED files=%d batches=%d records=%d elapsed_seconds=%.6f writes=0 canonical_accepted=false\n",
        result.Source.Files,result.VerifiedBatches,result.VerifiedRecords,result.Elapsed.Seconds())
    return nil
}

func requireRO(path string)error{
    if filepath.Clean(path)!=path{return errors.New("noncanonical source path")}
    i,err:=os.Lstat(path);if err!=nil{return err}
    if !i.IsDir()||i.Mode()&os.ModeSymlink!=0{return errors.New("source must be an actual directory")}
    var st syscall.Statfs_t
    if err:=syscall.Statfs(path,&st);err!=nil{return err}
    var typ []byte
    for _,c:=range st.Fstypename{if c==0{break};typ=append(typ,byte(c))}
    if string(typ)!="nullfs"||st.Flags&0x1==0{return errors.New("source must be read-only FreeBSD nullfs")}
    return nil
}

func printSourceMetrics(mode string,s sensorc1.FrozenSummary){
    fmt.Printf("PATHFINDER_C1_LOCAL_SOURCE_METRICS mode=%s readers=%d preparers=%d peak_raw_queue=%d read_hash_seconds=%.6f prepare_seconds=%.6f admission_seconds=%.6f durations=summed_worker_time\n",
        mode,s.LocalReaderWorkers,s.LocalPreparationWorkers,s.LocalPeakRawQueue,s.LocalReadTime.Seconds(),s.LocalPrepareTime.Seconds(),s.LocalAdmissionTime.Seconds())
}

type localResourceUsage struct {
    user,system float64
    rssKiB int64
    valid bool
}
func localProcessUsage()localResourceUsage{
    var r syscall.Rusage
    if err:=syscall.Getrusage(syscall.RUSAGE_SELF,&r);err!=nil{return localResourceUsage{}}
    return localResourceUsage{
        user:float64(r.Utime.Sec)+float64(r.Utime.Usec)/1e6,
        system:float64(r.Stime.Sec)+float64(r.Stime.Usec)/1e6,
        rssKiB:int64(r.Maxrss),valid:true,
    }
}
func printProcessUsage(mode string,before localResourceUsage,records int64){
    after:=localProcessUsage()
    if !before.valid||!after.valid{
        fmt.Printf("PATHFINDER_C1_LOCAL_PROCESS_USAGE mode=%s available=false scope=self_only\n",mode)
        return
    }
    user,system:=after.user-before.user,after.system-before.system
    cpu:=user+system
    rate:=0.0
    if cpu>0{rate=float64(records)/cpu}
    // FreeBSD ru_maxrss is the lifetime maximum resident set in KiB.
    // CPU excludes SQL backend processes and other host services.
    fmt.Printf("PATHFINDER_C1_LOCAL_PROCESS_USAGE mode=%s available=true user_cpu_seconds=%.6f system_cpu_seconds=%.6f records_per_process_cpu_second=%.2f peak_rss_kib=%d scope=self_only\n",
        mode,user,system,rate,after.rssKiB)
}
