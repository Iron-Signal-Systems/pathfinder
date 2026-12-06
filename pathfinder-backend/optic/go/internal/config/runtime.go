package config

import (
 "bytes"
 "crypto/ed25519"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "path/filepath"
 "regexp"
 "strings"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/source"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/engine"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/pressure"
)

// Runtime holds service-specific settings independently of the foundation
// resource contract. No credentials, arbitrary DSN or provider endpoint
// overrides are allowed. The runtime has no implicit enabled source.
type Runtime struct {
 Version int `json:"version"`
 SocketDir string `json:"socket_dir"`
 SocketPort int `json:"socket_port"`
 Scope string `json:"scope"`
 PublicKeyHex string `json:"public_key_hex"`
 SampleDir string `json:"sample_dir"`
 LockDir string `json:"lock_dir"`
 ReceiptDir string `json:"receipt_dir"`
 StagingDir string `json:"staging_dir"`
 ArtifactDir string `json:"artifact_dir"`
 ZstdPath string `json:"zstd_path"`
 ZstdLevel int `json:"zstd_level"`
 StoredLimitBytes int64 `json:"stored_limit_bytes"`
 OverheadBytes int64 `json:"overhead_bytes"`
 SampleIntervalSeconds int `json:"sample_interval_seconds"`
 SampleTimeoutSeconds int `json:"sample_timeout_seconds"`
 SampleMaxAgeSeconds int `json:"sample_max_age_seconds"`
 RecoveryTimeoutSeconds int `json:"recovery_timeout_seconds"`
 JournalTimeoutSeconds int `json:"journal_timeout_seconds"`
 OperationTimeoutSeconds int `json:"operation_timeout_seconds"`
 CPUHighPercent int `json:"cpu_high_percent"`
 CPUCriticalPercent int `json:"cpu_critical_percent"`
 MemoryHighPercent int `json:"memory_high_percent"`
 MemoryCriticalPercent int `json:"memory_critical_percent"`
 RecoverySamples int `json:"recovery_samples"`
 MaxReceiptEntries int `json:"max_receipt_entries"`
 ProcessingMaxJobRecords int `json:"processing_max_job_records"`
 ProcessingMaxJobMiB int `json:"processing_max_job_mib"`
 ProcessingReserveMiB int `json:"processing_reserve_mib"`
 ProcessingRetrySeconds int `json:"processing_retry_seconds"`
 ProcessingMaxAttempts int `json:"processing_max_attempts"`
 HistoricalWorkBatch int `json:"historical_work_batch,omitempty"`
 CorrelationMaxMatches int `json:"correlation_max_matches,omitempty"`
 Projection *ProjectionRuntime `json:"projection,omitempty"`
 Collections []source.Collection `json:"collections"`
}
// Optional, disabled by omission. The acknowledgment seed is a separate
// private file, never a field in the runtime configuration.
type ProjectionRuntime struct{
 Authority string `json:"authority"`
 Epoch string `json:"epoch"`
 PendingDir string `json:"pending_dir"`
 AckDir string `json:"ack_dir"`
 AckKeyFile string `json:"ack_key_file"`
}
var projectionEpoch=regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")
var scopeRE=regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$")
func validPath(p string)bool{return filepath.IsAbs(p)&&p!="/"&&p==filepath.Clean(p)&&len(p)<=512&&!strings.ContainsAny(p,"\x00\r\n\t")}
func DecodeRuntime(r io.Reader,f Config,adapters []source.Adapter)(Runtime,error){
 var c Runtime
 data,e:=io.ReadAll(io.LimitReader(r,MaxConfigBytes+1));if e!=nil{return c,e};if len(data)>MaxConfigBytes{return c,errors.New("runtime configuration exceeds bound")}
 if e=checkJSON(data,true);e!=nil{return c,e}
 d:=json.NewDecoder(bytes.NewReader(data));d.DisallowUnknownFields();if e=d.Decode(&c);e!=nil{return Runtime{},e}
 if e=c.Validate(f,adapters);e!=nil{return Runtime{},e};return c,nil
}
func(c Runtime)PublicKey()(ed25519.PublicKey,error){
 k,e:=hex.DecodeString(c.PublicKeyHex);if e!=nil||len(k)!=ed25519.PublicKeySize||hex.EncodeToString(k)!=c.PublicKeyHex||bytes.Equal(k,make([]byte,ed25519.PublicKeySize)){return nil,errors.New("invalid pinned resource public key")};return ed25519.PublicKey(k),nil
}
func(c Runtime)Validate(f Config,adapters []source.Adapter)error{
 if e:=f.Validate();e!=nil{return e}
 if c.Version!=1||c.Collections==nil||!scopeRE.MatchString(c.Scope)||c.SocketPort<1||c.SocketPort>65535||len(c.SocketDir)>81||c.ZstdLevel<1||c.ZstdLevel>19||c.StoredLimitBytes<1||c.StoredLimitBytes>2<<30||c.StoredLimitBytes>f.Storage.ArtifactsGiB<<30||c.OverheadBytes<1||c.OverheadBytes>f.Storage.RuntimeGiB<<30{return errors.New("invalid runtime configuration")}
 paths:=[]string{c.SocketDir,c.SampleDir,c.LockDir,c.ReceiptDir,c.StagingDir,c.ArtifactDir}
 if c.HistoricalWorkBatch<0||c.HistoricalWorkBatch>4096{return errors.New("invalid historical intelligence work batch")}
 if c.CorrelationMaxMatches<0||c.CorrelationMaxMatches>1000000{return errors.New("invalid correlation match ceiling")}
 if c.Projection!=nil{v:=c.Projection;if !scopeRE.MatchString(v.Authority)||!projectionEpoch.MatchString(v.Epoch){return errors.New("invalid projection binding")};paths=append(paths,v.PendingDir,v.AckDir,v.AckKeyFile)}
 for i,p:=range paths{if !validPath(p){return errors.New("invalid runtime directory")};for _,q:=range paths[:i]{if p==q||strings.HasPrefix(p,q+"/")||strings.HasPrefix(q,p+"/"){return errors.New("runtime directories must be disjoint")}}}
 if !validPath(c.ZstdPath){return errors.New("invalid zstd executable")}
 if _,e:=c.PublicKey();e!=nil{return e}
 if c.SampleIntervalSeconds<1||c.SampleIntervalSeconds>60||c.SampleTimeoutSeconds<1||c.SampleTimeoutSeconds>c.SampleIntervalSeconds||c.SampleMaxAgeSeconds<c.SampleIntervalSeconds||c.SampleMaxAgeSeconds>300||c.RecoveryTimeoutSeconds<1||c.RecoveryTimeoutSeconds>3600||c.JournalTimeoutSeconds<1||c.JournalTimeoutSeconds>60||c.OperationTimeoutSeconds<1||c.OperationTimeoutSeconds>86400||c.MaxReceiptEntries<1||c.MaxReceiptEntries>65536{return errors.New("invalid runtime time or recovery bounds")}
 if c.ProcessingMaxJobRecords<1||c.ProcessingMaxJobRecords>1000000||c.ProcessingMaxJobMiB<f.Processing.MaxBatchMiB||c.ProcessingMaxJobMiB>1024||c.ProcessingReserveMiB<4*c.ProcessingMaxJobMiB||int64(c.ProcessingReserveMiB)>f.Storage.DatabaseGiB*1024||c.ProcessingRetrySeconds<60||c.ProcessingRetrySeconds>86400||c.ProcessingMaxAttempts<1||c.ProcessingMaxAttempts>16||f.Processing.OperationTimeoutSeconds>3600{return errors.New("invalid processing job bounds")}
 if _,e:=pressure.New(c.Engine(f).Pressure);e!=nil{return e}
 for _,v:=range c.Collections{if v.Enabled&&(v.CredentialRef!=""||v.MaxBytes>f.Storage.StagingGiB<<30){return errors.New("unsupported credential or acquisition capacity")}}
 return source.Validate(c.Collections,adapters)
}
func(c Runtime)Engine(f Config)engine.Config{
 sec:=func(n int)time.Duration{return time.Duration(n)*time.Second}
 return engine.Config{LockDir:c.LockDir,Pressure:pressure.Config{MaxWorkers:f.Workers.Acquisition.Max,RecoverySamples:c.RecoverySamples,MaxAge:sec(c.SampleMaxAgeSeconds),CPU:pressure.Threshold{High:c.CPUHighPercent,Critical:c.CPUCriticalPercent},Memory:pressure.Threshold{High:c.MemoryHighPercent,Critical:c.MemoryCriticalPercent},Storage:pressure.Threshold{High:f.Storage.HighPercent,Critical:f.Storage.CriticalPercent}},SampleInterval:sec(c.SampleIntervalSeconds),SampleTimeout:sec(c.SampleTimeoutSeconds),RecoveryTimeout:sec(c.RecoveryTimeoutSeconds),ScheduleTimeout:sec(c.JournalTimeoutSeconds),MaxReceiptEntries:c.MaxReceiptEntries}
}
