//go:build linux || freebsd || darwin

package sender

import(
 "context"
 "crypto/tls"
 "crypto/x509"
 "errors"
 "fmt"
 "os"
 "path/filepath"
 "runtime"
 "strconv"
 "testing"
 "time"
)

type integratedLane struct{
 stream,version string
 count int
 spool *ReleaseSpool
 writer *ActiveWriter
 store *ProducerStore
}
func integrationRow(mode,stream string,trial,i int)[]byte{
 var fields string
 switch stream{
 case "observations":fields=`"schema_version":"5","sensor_id":"sensor-a","observed":{},"context":{},"enrichment":{}`
 case "conntrack":fields=`"schema_version":"1","record_type":"conntrack_event","event_type":"new","original":{},"reply":{},"original_counters":{},"reply_counters":{}`
 case "identity":fields=`"schema_version":"1","record_type":"endpoint_identity_snapshot","endpoints":[]`
 case "health":fields=`"schema_version":"2","record_type":"sensor_health","capture":{},"conntrack":{},"identity":{},"storage":{},"producer_lifecycle":[{"stream":"observations","state":"running","since":"2026-11-20T10:45:25Z","pressure_retries":0,"pressure_expired":0}]`
 }
 return []byte(fmt.Sprintf(`{"observed_at":"2026-11-20T10:45:25Z",%s,"test_mode":%q,"test_trial":%d,"test_seq":%d}`+"\n",fields,fmt.Sprintf("%-8s",mode),trial,i))
}

// Separate process for each mode; same record sequence, batch sizes,
// polling/worker policy and actual backend endpoint. No live capture.
func TestActualReceiverFourLanes(t *testing.T){
 endpoint,mode:=os.Getenv("PATHFINDER_TEST_RECEIVER"),os.Getenv("PATHFINDER_TEST_WRITER_MODE")
 if endpoint==""||mode==""{t.Skip("isolated backend harness only")}
 if mode!="serial"&&mode!="linked"&&mode!="pipeline"{t.Fatal("unknown mode")}
 profile:=os.Getenv("PATHFINDER_TEST_COMPARISON_PROFILE")
 trial,err:=strconv.Atoi(os.Getenv("PATHFINDER_TEST_WRITER_TRIAL"));if err!=nil||trial<0||trial>2{t.Fatal("invalid trial")}
 scale,batchRecords:=1,256
 switch profile{case "","screen":case "extended":scale,batchRecords=8,2048;default:t.Fatal("unknown comparison profile")}
 totalRecords:=10496*scale
 batchBytes,releaseBytes,poolBytes:=1<<20,int64(4<<20),int64(32<<20)
 if profile=="extended"{batchBytes,releaseBytes,poolBytes=4<<20,32<<20,128<<20}
 pair,err:=tls.LoadX509KeyPair(os.Getenv("PATHFINDER_TEST_CERT"),os.Getenv("PATHFINDER_TEST_KEY"));if err!=nil{t.Fatal(err)}
 ca,err:=os.ReadFile(os.Getenv("PATHFINDER_TEST_CA"));if err!=nil{t.Fatal(err)}
 roots:=x509.NewCertPool();if !roots.AppendCertsFromPEM(ca){t.Fatal("test CA")}
 client,err:=NewClient(endpoint+BatchPath,"127.0.0.1",roots,pair,5*time.Second);if err!=nil{t.Fatal(err)}
 defer client.CloseIdleConnections()
 root,err:=filepath.EvalSymlinks(t.TempDir());if err!=nil{t.Fatal(err)}
 budget,err:=OpenVolumeBudget(filepath.Join(root,"volume"),32<<20,1<<20);if err!=nil{t.Fatal(err)}
 pool,err:=OpenPoolWithBudget(filepath.Join(root,"pool"),poolBytes,budget);if err!=nil{t.Fatal(err)}
 defer pool.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second);defer cancel()
 collect,stopCollect:=context.WithCancel(ctx);defer stopCollect()
 specs:=[]integratedLane{{stream:"observations",version:"5",count:8192*scale},{stream:"conntrack",version:"1",count:2048*scale},{stream:"identity",version:"1",count:128*scale},{stream:"health",version:"2",count:128*scale}}
 var spools []*ReleaseSpool
 want:=map[string]uint64{}
 for i:=range specs{
  l:=&specs[i]
  l.spool,err=OpenReleaseSpoolWithBudget(filepath.Join(root,"release",l.stream),"sensor-a",l.stream,l.version,releaseBytes,budget);if err!=nil{t.Fatal(err)}
  l.writer,err=OpenActiveWriter(ActiveConfig{Root:filepath.Join(root,"active",l.stream),MaxBytes:batchBytes,MaxRecords:batchRecords,RolloverInterval:time.Minute,SyncInterval:100*time.Millisecond,Budget:budget,ManagedReceipts:true,LinkReleases:mode!="serial",PipelineReleases:mode=="pipeline"},l.spool);if err!=nil{t.Fatal(err)}
  defer l.writer.Close()
  l.store,err=NewRetryingProducerStore(l.writer,collect,10*time.Second,5*time.Millisecond);if err!=nil{t.Fatal(err)}
  spools=append(spools,l.spool);want[l.stream]=uint64(l.count)
 }
 var memBefore,memAfter runtime.MemStats
 runtime.ReadMemStats(&memBefore)
 ioBefore,ioBeforeOK:=integrationProcIO()
 started:=time.Now()
 serviceCtx,stopService:=context.WithCancel(ctx);defer stopService()
 statuses:=make(chan ServiceStatus,1)
 serviceDone:=make(chan error,1)
 var final ServiceStatus
 cfg:=ServiceConfig{Delivery:DeliveryConfig{Workers:4,PollInterval:10*time.Millisecond,RetryBackoff:25*time.Millisecond,TransferTimeout:5*time.Second},
  Rollover:RolloverConfig{Interval:10*time.Millisecond,MaxReleasesPerIteration:8,MaxReceiptsPerIteration:64},HealthInterval:25*time.Millisecond,
  Emit:func(st ServiceStatus)error{
   if st.Final{final=st}
   select{case statuses<-st:default:}
   return nil
  }}
 go func(){serviceDone<-pool.RunService(serviceCtx,cfg,client,spools...)}()
 // One independent maintenance goroutine and one producer per lane.
 maintenanceDone:=make(chan error,len(specs));producerDone:=make(chan error,len(specs))
 for i:=range specs{
  l:=&specs[i]
  go func(){maintenanceDone<-l.writer.RunMaintenance(collect,nil)}()
  go func(){
   for seq:=0;seq<l.count;seq++{
    row:=integrationRow(mode,l.stream,trial,seq)
    n,e:=l.store.Write(row)
    if e!=nil||n!=len(row){producerDone<-fmt.Errorf("%s record %d: accepted %d: %v",l.stream,seq,n,e);return}
   }
   producerDone<-nil
  }()
 }
 var runErr error
 for range specs{runErr=errors.Join(runErr,<-producerDone)}
 collected:=time.Since(started)
 stopCollect()
 for range specs{runErr=errors.Join(runErr,<-maintenanceDone)}
 for _,l:=range specs{runErr=errors.Join(runErr,l.writer.Close());if l.writer.Stats().Released!=uint64(l.count){runErr=errors.Join(runErr,fmt.Errorf("%s release count differs",l.stream))}}
 // Wait for actual durable receipt settlement and all lane reclaimable
 // receipts. No timing is taken from a guessed delivery interval.
 drained:=false
 if runErr==nil{
  for !drained{
   select{
   case <-ctx.Done():runErr=ctx.Err();goto shutdown
   case st:=<-statuses:
    if !st.SnapshotComplete{continue}
    drained=len(st.Lanes)==4
    for _,l:=range st.Lanes{
     if l.DeliveryRecords!=want[l.Stream]||l.PendingBatches!=0||l.ReleaseBatches!=0{drained=false}
    }
   }
  }
 }
 shutdown:
 stopService()
 runErr=errors.Join(runErr,<-serviceDone)
 if runErr!=nil{t.Fatal(runErr)}
 for _,l:=range specs{
  if _,err=pool.CompactReceipts(l.spool,1024);err!=nil{t.Fatal(err)}
  keys,_,e:=l.spool.keysAndUsed();if e!=nil||len(keys)!=0{t.Fatal(l.stream,keys,e)}
 }
 if q,e:=pool.Pending();e!=nil||len(q)!=0{t.Fatal(q,e)}
 pool.mu.Lock();used,e:=pool.used();pool.mu.Unlock()
 if e!=nil||used!=0{t.Fatal("pool not fully reclaimed",used,e)}
 if !final.Final||!final.SnapshotComplete||len(final.Lanes)!=4{t.Fatal("incomplete final status",final)}
 for _,l:=range final.Lanes{if l.DeliveryRecords!=want[l.Stream]||l.PendingBatches!=0||l.ReleaseBatches!=0{t.Fatal(l)}}
 elapsed:=time.Since(started)
 runtime.ReadMemStats(&memAfter)
 ioAfter,ioAfterOK:=integrationProcIO()
 if ioBeforeOK&&ioAfterOK&&ioAfter.read>=ioBefore.read&&ioAfter.write>=ioBefore.write&&ioAfter.cancelled>=ioBefore.cancelled&&ioAfter.wchar>=ioBefore.wchar{
  t.Logf("FOUR_LANE_IO mode=%s available=true read_bytes=%d write_bytes=%d cancelled_write_bytes=%d wchar=%d",mode,ioAfter.read-ioBefore.read,ioAfter.write-ioBefore.write,ioAfter.cancelled-ioBefore.cancelled,ioAfter.wchar-ioBefore.wchar)
 }else{t.Logf("FOUR_LANE_IO mode=%s available=false",mode)}
 if rss,ok:=integrationPeakRSS();ok{t.Logf("FOUR_LANE_RSS mode=%s available=true peak_rss_kib=%d",mode,rss)}else{t.Logf("FOUR_LANE_RSS mode=%s available=false",mode)}
 var retries,expired uint64
 for _,l:=range specs{p:=l.store.PressureStats();retries+=p.Retries;expired+=p.Expired}
 if expired!=0{t.Fatal("unexpected admission expiry",expired)}
 t.Logf("FOUR_LANE_RECEIVER_PASS mode=%s trial=%d profile=%s records=%d collection_seconds=%.6f end_to_end_seconds=%.6f records_per_second=%.2f allocated_bytes=%d heap_system_bytes=%d pressure_retries=%d pressure_expired=%d",mode,trial,profile,totalRecords,collected.Seconds(),elapsed.Seconds(),float64(totalRecords)/elapsed.Seconds(),memAfter.TotalAlloc-memBefore.TotalAlloc,memAfter.HeapSys,retries,expired)
}
