package retention

import (
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "io"
 "path/filepath"
 "regexp"
 "time"
)

// RuntimeConfig is loaded from the SoR maintenance configuration file.
// No implicit storage paths, timings or destructive activation.
type RuntimeConfig struct {
 Retention json.RawMessage `json:"retention"`
 ReadyDir string `json:"ready_dir"`
 Socket string `json:"socket"`
 Role string `json:"role"`
 FastSpace string `json:"fast_tablespace"`
 WarmSpace string `json:"warm_tablespace"`
 ColdSpace string `json:"cold_tablespace"`
 AheadDays *int `json:"ahead_days"`
 MaxMoves *int `json:"max_moves_per_pass"`
 MaxExpirations *int `json:"max_expirations_per_pass"`
 BatchLimit *int `json:"batch_limit"`
 CorrelationBatches *int `json:"correlation_batches_per_pass"`
 Interval string `json:"interval"`
 PassTimeout string `json:"pass_timeout"`
 WirelessAdmission bool `json:"wireless_admission"`
}

var rolePattern=regexp.MustCompile("^[A-Za-z_][A-Za-z0-9_-]{0,62}$")
func ParseRuntime(data []byte)(RuntimeConfig,MaintenanceSettings,time.Duration,time.Duration,error){
 var r RuntimeConfig
 var s MaintenanceSettings
 fail:=func(e error)(RuntimeConfig,MaintenanceSettings,time.Duration,time.Duration,error){return RuntimeConfig{},MaintenanceSettings{},0,0,e}
 if len(data)==0||len(data)>16384{return fail(errors.New("invalid maintenance configuration size"))}
 // Reject duplicate and unknown top-level fields as well as duplicate
 // retention fields (the existing strict policy decoder handles those).
 d:=json.NewDecoder(bytes.NewReader(data))
 t,e:=d.Token();if e!=nil||t!=json.Delim('{'){return fail(errors.New("maintenance object required"))}
 seen:=map[string]bool{}
 for d.More(){
  t,e=d.Token();if e!=nil{return fail(e)}
  k,ok:=t.(string);if !ok||seen[k]{return fail(errors.New("duplicate maintenance field"))};seen[k]=true
  var raw json.RawMessage
  if e=d.Decode(&raw);e!=nil{return fail(e)}
  if bytes.Equal(bytes.TrimSpace(raw),[]byte("null")){return fail(errors.New("null maintenance field"))}
 }
 if _,e=d.Token();e!=nil{return fail(e)}
 if _,e=d.Token();e!=io.EOF{return fail(errors.New("trailing maintenance configuration"))}
 d=json.NewDecoder(bytes.NewReader(data));d.DisallowUnknownFields()
 if e=d.Decode(&r);e!=nil{return fail(e)}
 for _,k:=range []string{"retention","ready_dir","socket","role","fast_tablespace","warm_tablespace","cold_tablespace","ahead_days","max_moves_per_pass","batch_limit","correlation_batches_per_pass","interval","pass_timeout"}{
  if !seen[k]{return fail(errors.New("all maintenance fields required"))}
 }
 if r.AheadDays==nil||r.MaxMoves==nil||r.BatchLimit==nil||r.CorrelationBatches==nil{return fail(errors.New("all maintenance fields required"))}
 for _,p:=range []string{r.ReadyDir,r.Socket}{
  if !filepath.IsAbs(p)||filepath.Clean(p)!=p||p=="/"{return fail(errors.New("canonical absolute maintenance paths required"))}
 }
 if !rolePattern.MatchString(r.Role){return fail(errors.New("invalid local database role"))}
 p,e:=Parse(r.Retention);if e!=nil{return fail(e)}
 s=MaintenanceSettings{Policy:p,FastSpace:r.FastSpace,WarmSpace:r.WarmSpace,ColdSpace:r.ColdSpace,AheadDays:*r.AheadDays,MaxMovesPerPass:*r.MaxMoves,BatchLimit:*r.BatchLimit,CorrelationBatchesPerPass:*r.CorrelationBatches}
 if r.MaxExpirations!=nil{s.MaxExpirationsPerPass=*r.MaxExpirations}
 if _,e=s.spaces();e!=nil{return fail(e)}
 if s.CorrelationBatchesPerPass<1||s.CorrelationBatchesPerPass>s.BatchLimit{return fail(errors.New("invalid correlation work limit"))}
 interval,e:=time.ParseDuration(r.Interval);if e!=nil||interval<time.Minute||interval>24*time.Hour{return fail(errors.New("maintenance interval must be 1m..24h"))}
 timeout,e:=time.ParseDuration(r.PassTimeout);if e!=nil||timeout<time.Second||timeout>30*time.Minute||timeout>=interval{return fail(errors.New("pass timeout must be 1s..30m and shorter than interval"))}
 return r,s,interval,timeout,nil
}

// RunPeriodic runs synchronously: one bounded pass at a time, with the
// configured delay after completion. Cancellation interrupts waiting and
// passes. There are no concurrent maintenance workers or catch-up storms.
// The caller supplies reporting and connection lifecycle.
func RunPeriodic(ctx context.Context,interval,timeout time.Duration,once bool,pass func(context.Context)error,report func(error))error{
 if ctx==nil||interval<=0||timeout<=0||timeout>=interval||pass==nil||report==nil{return errors.New("invalid maintenance runtime")}
 for {
  if e:=ctx.Err();e!=nil{return e}
  work,cancel:=context.WithTimeout(ctx,timeout)
  e:=pass(work);cancel()
  report(e)
  if once{return e}
  timer:=time.NewTimer(interval)
  select{
  case <-ctx.Done():timer.Stop();return ctx.Err()
  case <-timer.C:
  }
 }
}
