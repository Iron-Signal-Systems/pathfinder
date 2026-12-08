package main

import(
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "os"
 "path/filepath"
 "regexp"
 "runtime"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/managedprofile"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/capture"
)

type managedLaneConfig struct{
 BatchBytes int `json:"batch_bytes,omitempty"`
 BatchSafetyBytes int `json:"batch_safety_bytes,omitempty"`
 BatchRecords int `json:"batch_records"`
 ReleaseBytes int64 `json:"release_bytes"`
 RolloverSeconds int64 `json:"rollover_seconds"`
 SyncSeconds int64 `json:"sync_seconds"`
 AdmissionWaitMS int64 `json:"admission_wait_ms,omitempty"`
 AdmissionRetryMS int64 `json:"admission_retry_ms,omitempty"`
 LinkReleases bool `json:"link_releases,omitempty"`
 PipelineReleases bool `json:"pipeline_releases,omitempty"`
}
type managedDynamicCapture struct{
 PollSeconds int64 `json:"poll_seconds"`
 StopSeconds int64 `json:"stop_seconds"`
 MaxWorkers int `json:"max_workers"`
}
type managedWiFiConfig struct{
 Interface string `json:"interface"`
 IntervalSeconds int64 `json:"interval_seconds"`
 OperationTimeoutSeconds int64 `json:"operation_timeout_seconds"`
 PassiveScan bool `json:"passive_scan"`
 WindowSeconds int32 `json:"window_seconds"`
 SummaryFlushSeconds int64 `json:"summary_flush_seconds"`
 SummaryMaxEntries int `json:"summary_max_entries"`
 SummaryMaxKeyBytes int `json:"summary_max_key_bytes"`
}
type managedBluetoothConfig struct{
 Controller uint16 `json:"controller"`
 LESec int64 `json:"le_seconds"`
 ClassicSec int64 `json:"classic_seconds"`
 IdleSec int64 `json:"idle_seconds"`
 OperationTimeoutSeconds int64 `json:"operation_timeout_seconds"`
 BusSocket string `json:"bus_socket"`
 WindowSeconds int32 `json:"window_seconds"`
 SummaryFlushSeconds int64 `json:"summary_flush_seconds"`
 SummaryMaxEntries int `json:"summary_max_entries"`
 SummaryMaxKeyBytes int `json:"summary_max_key_bytes"`
}
type managedConfig struct{
 WiFi *managedWiFiConfig `json:"wifi,omitempty"`
 Bluetooth *managedBluetoothConfig `json:"bluetooth,omitempty"`

 SensorID string `json:"sensor_id"`
 ObservationSchema string `json:"observation_schema,omitempty"`
 Root string `json:"root"`
 MinFreeBytes uint64 `json:"min_free_bytes"`
 SettlementReserveBytes uint64 `json:"settlement_reserve_bytes"`
 DynamicCapture *managedDynamicCapture `json:"dynamic_capture,omitempty"`
 UploadRegistrationSocket string `json:"upload_registration_socket,omitempty"`
 Interfaces []string `json:"interfaces"`
 SelfExclusions []capture.SelfExclusion `json:"self_exclusions,omitempty"`
 Promiscuous bool `json:"promiscuous,omitempty"`
 ObservationQueue int `json:"observation_queue"`
 ObservationWriteBytes int `json:"observation_write_bytes,omitempty"`
 PacketSocketBytes int `json:"packet_socket_bytes"`
 ConntrackSocketBytes int `json:"conntrack_socket_bytes"`
 IdentityIntervalSeconds int64 `json:"identity_interval_seconds"`
 HealthIntervalSeconds int64 `json:"health_interval_seconds"`
 LeasePath string `json:"lease_path"`
 HostsPath string `json:"hosts_path"`
 Lanes map[string]managedLaneConfig `json:"lanes"`
}
var managedStreams=managedprofile.Streams()
func(c managedConfig) enabledStreams()[]string{return managedprofile.EnabledCandidate(c.Lanes)}
var managedSensorID=regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)
func managedDuration(n int64)bool{return n>=1&&n<=86400}
func(c managedConfig) observationVersion()string{if c.ObservationSchema==""{return "6"};return c.ObservationSchema}
func(c managedConfig) validate()error{
 if c.observationVersion()!="6"&&c.observationVersion()!="7"{return errors.New("invalid managed observation schema")}
 if c.observationVersion()=="7"{
  l:=c.Lanes["observations"]
  if l.BatchSafetyBytes==0||!l.LinkReleases||l.PipelineReleases{return errors.New("V7 candidate requires bounded linked serial custody")}
 }
 if !managedSensorID.MatchString(c.SensorID)||c.SensorID=="not_known"||c.SensorID=="no_record"||!filepath.IsAbs(c.Root)||filepath.Clean(c.Root)!=c.Root||c.Root=="/"||
 c.MinFreeBytes==0||c.SettlementReserveBytes<64<<10||c.MinFreeBytes>^uint64(0)-c.SettlementReserveBytes||
 (len(c.Interfaces)==0&&c.DynamicCapture==nil)||c.ObservationQueue<1||c.ObservationQueue>262144||c.PacketSocketBytes<1||c.PacketSocketBytes>128<<20||
 !managedDuration(c.HealthIntervalSeconds){
  return errors.New("invalid managed sensor configuration")
 }
 if c.DynamicCapture!=nil{
  d:=c.DynamicCapture
  if len(c.Interfaces)!=0||len(c.SelfExclusions)!=0||c.UploadRegistrationSocket==""||d.PollSeconds<1||d.PollSeconds>3600||d.StopSeconds<1||d.StopSeconds>60||d.MaxWorkers<1||d.MaxWorkers>4096{return errors.New("invalid dynamic capture policy")}
 }
 if c.UploadRegistrationSocket!=""{
  p:=c.UploadRegistrationSocket
  if !filepath.IsAbs(p)||filepath.Clean(p)!=p||p=="/"||filepath.Dir(p)=="/"||len(c.SelfExclusions)!=0||c.observationVersion()!="7"{return errors.New("invalid upload registration policy")}
 }
 if _,err:=capture.CompileSelfExclusions(c.SelfExclusions,c.Interfaces);err!=nil{return err}
 if err:=managedprofile.ValidateCandidate(c.Lanes);err!=nil{return err}
 _,wifiLane:=c.Lanes["wifi"];_,classicLane:=c.Lanes["bluetooth_classic"];_,leLane:=c.Lanes["bluetooth_le"];btLane:=classicLane||leLane
 if wifiLane!=(c.WiFi!=nil)||btLane!=(c.Bluetooth!=nil)||classicLane!=leLane{return errors.New("wireless lane and acquisition configuration must agree; Bluetooth requires independent Classic and LE lanes")}
 if wifiLane||btLane{
  if c.observationVersion()!="7"||runtime.GOOS!="linux"||(runtime.GOARCH!="arm64"&&runtime.GOARCH!="amd64"){return errors.New("candidate wireless requires Linux arm64/amd64 V7")}
 }
 if w:=c.WiFi;w!=nil{
  if !regexp.MustCompile(`^[A-Za-z0-9_.-]{1,15}$`).MatchString(w.Interface)||w.Interface=="."||w.Interface==".."||!managedDuration(w.IntervalSeconds)||w.OperationTimeoutSeconds<1||w.OperationTimeoutSeconds>60||w.WindowSeconds<1||w.WindowSeconds>3600||3600%w.WindowSeconds!=0||w.SummaryFlushSeconds<1||w.SummaryFlushSeconds>3600||w.SummaryMaxEntries<1||w.SummaryMaxEntries>1000000||w.SummaryMaxKeyBytes<1||w.SummaryMaxKeyBytes>1<<30{return errors.New("invalid canonical Wi-Fi acquisition policy")}
 }
 if b:=c.Bluetooth;b!=nil{
  if b.WindowSeconds<1||b.WindowSeconds>3600||3600%b.WindowSeconds!=0||b.SummaryFlushSeconds<1||b.SummaryFlushSeconds>3600||b.SummaryMaxEntries<1||b.SummaryMaxEntries>1000000||b.SummaryMaxKeyBytes<1||b.SummaryMaxKeyBytes>1<<30||b.Controller==65535||b.LESec<0||b.ClassicSec<0||b.LESec>86400||b.ClassicSec>86400||b.LESec+b.ClassicSec==0||b.IdleSec<0||b.IdleSec>86400||b.OperationTimeoutSeconds<1||b.OperationTimeoutSeconds>60||!filepath.IsAbs(b.BusSocket)||filepath.Clean(b.BusSocket)!=b.BusSocket||b.BusSocket=="/"{return errors.New("invalid Bluetooth acquisition policy")}
 }
 if _,ok:=c.Lanes["conntrack"];ok{if c.ConntrackSocketBytes<1||c.ConntrackSocketBytes>128<<20{return errors.New("invalid conntrack socket buffer")}}else if c.ConntrackSocketBytes!=0{return errors.New("disabled conntrack lane has socket configuration")}
 if _,ok:=c.Lanes["identity"];ok{if !managedDuration(c.IdentityIntervalSeconds)||!filepath.IsAbs(c.LeasePath)||c.HostsPath!=""&&!filepath.IsAbs(c.HostsPath){return errors.New("invalid identity source configuration")}}else if c.IdentityIntervalSeconds!=0||c.LeasePath!=""||c.HostsPath!=""{return errors.New("disabled identity lane has source configuration")}
 if c.ObservationWriteBytes!=0&&(c.ObservationWriteBytes<4<<10||c.ObservationWriteBytes>256<<10||c.Lanes["observations"].BatchSafetyBytes==0||c.Lanes["observations"].PipelineReleases){return errors.New("invalid managed observation write coalescing")}
 seen:=map[string]bool{}
 for _,name:=range c.Interfaces{if name==""||seen[name]{return errors.New("invalid or duplicate capture interface")};seen[name]=true}
 for _,name:=range c.enabledStreams(){
  l,ok:=c.Lanes[name]
  if !ok||!l.validBatchPolicy()||
   l.ReleaseBytes<int64(l.byteCeiling())+(16<<10)+4||!managedDuration(l.RolloverSeconds)||!managedDuration(l.SyncSeconds)||l.SyncSeconds>l.RolloverSeconds||!validAdmissionPolicy(l){
   return fmt.Errorf("invalid managed lane %s",name)
  }
 }
 return nil
}
// The chosen single-source linked mode is independent of pipeline concurrency.
func(l managedLaneConfig) linkedPublication()bool{return l.LinkReleases||l.PipelineReleases}
func validAdmissionPolicy(l managedLaneConfig)bool{
 if l.AdmissionWaitMS==0{return l.AdmissionRetryMS==0&&!l.PipelineReleases}
 return l.AdmissionWaitMS>=1&&l.AdmissionWaitMS<=30000&&l.AdmissionRetryMS>=1&&l.AdmissionRetryMS<=l.AdmissionWaitMS
}
func loadManagedConfig(path string)(managedConfig,error){
 var c managedConfig
 f,err:=os.Open(path);if err!=nil{return c,err};defer f.Close()
 info,err:=f.Stat();if err!=nil{return c,err}
 if !info.Mode().IsRegular()||info.Size()>256<<10{return c,errors.New("invalid managed configuration file")}
 dec:=json.NewDecoder(io.LimitReader(f,256<<10));dec.DisallowUnknownFields()
 if err=dec.Decode(&c);err!=nil{return c,err}
 var extra any
 if err=dec.Decode(&extra);err!=io.EOF{return c,errors.New("trailing managed configuration")}
 return c,c.validate()
}
func seconds(n int64)time.Duration{return time.Duration(n)*time.Second}

// Explicit safety-only profile: the configurable count and duration
// control ordinary rollover; byte ceiling is an exceptional safety cap.
func(l managedLaneConfig) byteCeiling()int{if l.BatchSafetyBytes!=0{return l.BatchSafetyBytes};return l.BatchBytes}
func(l managedLaneConfig) validBatchPolicy()bool{
 if l.BatchRecords<1{return false}
 if l.BatchSafetyBytes!=0{return l.BatchBytes==0&&l.LinkReleases&&!l.PipelineReleases&&l.BatchSafetyBytes>0&&l.BatchSafetyBytes<=bulk.MaxMemberBytes&&l.BatchRecords<=bulk.MaxMemberRecords}
 return l.BatchBytes>0&&l.BatchBytes<=bulk.MaxBufferedMemberBytes&&l.BatchRecords<=bulk.MaxBufferedMemberRecords
}
