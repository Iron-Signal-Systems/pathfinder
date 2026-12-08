//go:build linux || freebsd || darwin

package main

import(
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net/url"
 "os"
 "path/filepath"
 "regexp"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/sender"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/managedprofile"
)
type Config struct{
 WirelessAdmission bool `json:"wireless_admission,omitempty"`
 SensorID string `json:"sensor_id"`
 ObservationSchema string `json:"observation_schema,omitempty"`
 Root string `json:"root"`
 MinFreeBytes uint64 `json:"min_free_bytes"`
 SettlementReserveBytes uint64 `json:"settlement_reserve_bytes"`
 ReleaseBytes map[string]int64 `json:"release_bytes"`
 PoolBytes int64 `json:"pool_bytes"`
 BacklogTargetSeconds int64 `json:"backlog_target_seconds,omitempty"`
 BacklogWarningPercent int `json:"backlog_warning_percent,omitempty"`
 BacklogCriticalPercent int `json:"backlog_critical_percent,omitempty"`
 Workers int `json:"workers"`
 BulkBytes int64 `json:"bulk_bytes,omitempty"`
 RolloverSeconds int64 `json:"rollover_seconds"`
 PollSeconds int64 `json:"poll_seconds"`
 RetrySeconds int64 `json:"retry_seconds"`
 TimeoutSeconds int64 `json:"timeout_seconds"`
 HealthSeconds int64 `json:"health_seconds"`
 MaxReleases int `json:"max_releases_per_iteration"`
 MaxReceipts int `json:"max_receipts_per_iteration"`
 Endpoint string `json:"endpoint"`
 UploadRegistrationSocket string `json:"upload_registration_socket,omitempty"`
 EgressInterface string `json:"egress_interface,omitempty"`
 EgressDNSServer string `json:"egress_dns_server,omitempty"`
 ServerName string `json:"server_name"`
 ClientURI string `json:"client_uri"`
 Certificate string `json:"certificate"`
 PrivateKey string `json:"private_key"`
 TrustCA string `json:"trust_ca"`
 ReceiverCRL string `json:"receiver_crl"`
 CRLCheckpoint string `json:"crl_checkpoint"`
 ReceiverIntermediates string `json:"receiver_intermediates,omitempty"`
 CRLSourceURL string `json:"crl_source_url,omitempty"`
 CRLSourceCA string `json:"crl_source_ca,omitempty"`
 CRLRefreshSeconds int64 `json:"crl_refresh_seconds,omitempty"`
}
var streams=managedprofile.Streams()
func(c Config) enabledStreams()[]string{if c.WirelessAdmission{return managedprofile.EnabledCandidate(c.ReleaseBytes)};return managedprofile.Enabled(c.ReleaseBytes)}
var sensorIDPattern=regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)
func validPath(p string)bool{return filepath.IsAbs(p)&&filepath.Clean(p)==p&&p!="/"}
func validInterval(n int64)bool{return n>=1&&n<=86400}
func secs(n int64)time.Duration{return time.Duration(n)*time.Second}
func(c Config) egress()sender.EgressConfig{return sender.EgressConfig{Interface:c.EgressInterface,DNSServer:c.EgressDNSServer,RegistrationSocket:c.UploadRegistrationSocket}}
func(c Config) observationVersion()string{if c.ObservationSchema==""{return sender.ManagedObservationVersion};return c.ObservationSchema}
func(c Config) validate()error{
 if c.observationVersion()!=sender.ManagedObservationVersion&&c.observationVersion()!=sender.CandidateObservationVersion{return errors.New("invalid managed sender observation schema")}
 if c.observationVersion()==sender.CandidateObservationVersion&&c.BulkBytes==0{return errors.New("V7 sender requires durable bulk mode")}
 if c.UploadRegistrationSocket!=""&&(!validPath(c.UploadRegistrationSocket)||filepath.Dir(c.UploadRegistrationSocket)=="/"||c.EgressInterface==""||c.observationVersion()!=sender.CandidateObservationVersion){return errors.New("invalid upload registration policy")}
 if err:=c.egress().Validate();err!=nil{return err}
 if !sensorIDPattern.MatchString(c.SensorID)||c.SensorID=="no_record"||c.SensorID=="not_known"||!validPath(c.Root)||
 c.MinFreeBytes==0||c.SettlementReserveBytes<64<<10||c.MinFreeBytes>^uint64(0)-c.SettlementReserveBytes||
 c.PoolBytes<=16<<10||c.Workers<1||c.Workers>16||
 !validInterval(c.RolloverSeconds)||!validInterval(c.PollSeconds)||!validInterval(c.RetrySeconds)||!validInterval(c.TimeoutSeconds)||!validInterval(c.HealthSeconds)||
 c.MaxReleases<1||c.MaxReleases>65536||c.MaxReceipts<1||c.MaxReceipts>65536||
 !validPath(c.Certificate)||!validPath(c.PrivateKey)||!validPath(c.TrustCA)||!validPath(c.ReceiverCRL)||!validPath(c.CRLCheckpoint)||c.CRLCheckpoint==c.ReceiverCRL||c.CRLCheckpoint==c.Certificate||c.CRLCheckpoint==c.PrivateKey||c.CRLCheckpoint==c.TrustCA||c.PrivateKey==c.Certificate||c.PrivateKey==c.TrustCA||c.ServerName==""{
  return errors.New("invalid sender configuration")
 }
 if c.BulkBytes!=0&&(c.BulkBytes<8<<20||c.BulkBytes>4<<30||c.Workers!=1||c.TimeoutSeconds<60||c.TimeoutSeconds>1800){return errors.New("bulk requires 8 MiB..4 GiB, one streaming worker, timeout 60..1800 seconds")}
 if err:=c.backlogPolicy().Validate();err!=nil{return err}
 if c.BacklogTargetSeconds<0||c.BacklogTargetSeconds>31536000||c.BacklogTargetSeconds==0&&(c.BacklogWarningPercent!=0||c.BacklogCriticalPercent!=0)||c.BacklogTargetSeconds>0&&c.BulkBytes==0{return errors.New("invalid backlog policy; streaming container mode required")}
 if c.ReceiverIntermediates!=""&&!validPath(c.ReceiverIntermediates){return errors.New("invalid receiver intermediate path")}
 if c.CRLSourceURL!=""{
  u,err:=url.Parse(c.CRLSourceURL)
  if err!=nil||u.Scheme!="https"||u.Hostname()==""||u.Path==""||u.User!=nil||u.Fragment!=""||u.RawQuery!=""||u.ForceQuery||!validPath(c.CRLSourceCA)||!validInterval(c.CRLRefreshSeconds){return errors.New("invalid CRL acquisition policy")}
 }else if c.CRLSourceCA!=""||c.CRLRefreshSeconds!=0{return errors.New("CRL source configuration is incomplete")}
 if c.WirelessAdmission{
  if c.observationVersion()!=sender.CandidateObservationVersion||c.BulkBytes==0||c.UploadRegistrationSocket==""{return errors.New("wireless admission requires V7 durable bulk and registered egress")}
  _,wifi:=c.ReleaseBytes["wifi"];_,classic:=c.ReleaseBytes["bluetooth_classic"];_,le:=c.ReleaseBytes["bluetooth_le"];if !wifi&&!classic&&!le{return errors.New("wireless admission requires canonical radio lanes")}
  if err:=managedprofile.ValidateCandidate(c.ReleaseBytes);err!=nil{return err}
 }else if err:=managedprofile.Validate(c.ReleaseBytes);err!=nil{return err}
 for _,s:=range c.enabledStreams(){if c.ReleaseBytes[s]<=16<<10{return fmt.Errorf("invalid release limit for %s",s)}}
 u,err:=url.Parse(c.Endpoint)
 if err!=nil||u.Scheme!="https"||u.Hostname()==""||u.Path!=sender.BatchPath||u.RawPath!=""||u.RawQuery!=""||u.ForceQuery||u.Fragment!=""||u.User!=nil{return errors.New("invalid sender receiver endpoint")}
 u,err=url.Parse(c.ClientURI)
 if err!=nil||u.Scheme!="spiffe"||u.Host==""||u.Path==""||u.RawQuery!=""||u.ForceQuery||u.Fragment!=""||u.User!=nil{return errors.New("invalid sender client URI identity")}
 return nil
}
func loadConfig(path string)(Config,error){
 var c Config
 f,err:=os.Open(path);if err!=nil{return c,err};defer f.Close()
 info,err:=f.Stat();if err!=nil{return c,err}
 if !info.Mode().IsRegular()||info.Size()>256<<10{return c,errors.New("invalid sender configuration file")}
 dec:=json.NewDecoder(io.LimitReader(f,256<<10));dec.DisallowUnknownFields()
 if err=dec.Decode(&c);err!=nil{return c,err}
 var extra any
 if err=dec.Decode(&extra);err!=io.EOF{return c,errors.New("trailing sender configuration")}
 return c,c.validate()
}

func(c Config)backlogPolicy()sender.BacklogPolicy{return sender.BacklogPolicy{Target:secs(c.BacklogTargetSeconds),WarningPercent:c.BacklogWarningPercent,CriticalPercent:c.BacklogCriticalPercent}}
