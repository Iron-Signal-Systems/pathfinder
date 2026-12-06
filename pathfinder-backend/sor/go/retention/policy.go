// Package retention computes observation-age cutoffs. It performs no I/O,
// DDL, movement, or deletion. Execution requires independently verified
// closed cohorts and separately authorized maintenance.
package retention

import (
 "bytes"
 "encoding/json"
 "errors"
 "io"
 "time"
)

type Policy struct {
 FastDays int `json:"fast_days"`
 WarmCutoffDays int `json:"warm_cutoff_days"`
 ColdExpirationEnabled bool `json:"cold_expiration_enabled"`
 ColdExpirationDays int `json:"cold_expiration_days"`
}

type Tier string

const (
 Fast Tier = "fast"
 Warm Tier = "warm"
 Cold Tier = "cold"
 Expired Tier = "expired"
)

type Cutoffs struct {
 FastBefore time.Time
 WarmBefore time.Time
 ColdBefore time.Time
 ExpirationEnabled bool
 now time.Time
}

func (p Policy) Validate() error {
 if p.FastDays < 1 || p.WarmCutoffDays <= p.FastDays || p.ColdExpirationDays <= p.WarmCutoffDays || p.ColdExpirationDays > 36500 {
  return errors.New("retention requires ordered positive day cutoffs, at most 36500 days")
 }
 return nil
}

// Parse decodes the retention object, not the surrounding service config.
// All fields are mandatory even when expiration is disabled. Reject unknown,
// duplicate, null and trailing fields rather than silently enabling expiry.
func Parse(data []byte) (Policy,error) {
 var p Policy
 if len(data)==0 || len(data)>4096 {return p,errors.New("invalid retention config size")}
 d:=json.NewDecoder(bytes.NewReader(data))
 t,e:=d.Token()
 if e!=nil || t!=json.Delim('{'){return p,errors.New("retention object required")}
 seen:=map[string]bool{}
 for d.More(){
  t,e=d.Token();if e!=nil{return Policy{},e}
  k,ok:=t.(string);if !ok||seen[k]{return Policy{},errors.New("duplicate or invalid retention key")}
  seen[k]=true
  switch k{
  case "fast_days","warm_cutoff_days","cold_expiration_days":
   var v *int
   if e=d.Decode(&v);e!=nil||v==nil{return Policy{},errors.New("integer retention days required")}
   switch k{case "fast_days":p.FastDays=*v;case "warm_cutoff_days":p.WarmCutoffDays=*v;case "cold_expiration_days":p.ColdExpirationDays=*v}
  case "cold_expiration_enabled":
   var v *bool
   if e=d.Decode(&v);e!=nil||v==nil{return Policy{},errors.New("explicit expiration boolean required")}
   p.ColdExpirationEnabled=*v
  default:return Policy{},errors.New("unknown retention field")
  }
 }
 t,e=d.Token();if e!=nil||t!=json.Delim('}')||len(seen)!=4{return Policy{},errors.New("incomplete retention configuration")}
 if _,e=d.Token();e!=io.EOF{return Policy{},errors.New("trailing retention configuration")}
 if e=p.Validate();e!=nil{return Policy{},e}
 return p,nil
}

func (p Policy) At(now time.Time) (Cutoffs,error) {
 if e:=p.Validate();e!=nil{return Cutoffs{},e}
 if now.IsZero(){return Cutoffs{},errors.New("explicit evaluation time required")}
 now=now.UTC()
 return Cutoffs{FastBefore:now.AddDate(0,0,-p.FastDays),WarmBefore:now.AddDate(0,0,-p.WarmCutoffDays),ColdBefore:now.AddDate(0,0,-p.ColdExpirationDays),ExpirationEnabled:p.ColdExpirationEnabled,now:now},nil
}

// ObservationTier is the exact logical retention boundary, independent of
// delivery time. Future timestamps are rejected for explicit intake handling.
func (c Cutoffs) ObservationTier(observed time.Time) (Tier,error) {
 if c.now.IsZero()||observed.IsZero()||observed.After(c.now){return "",errors.New("invalid observation or cutoff time")}
 switch {
 case c.ExpirationEnabled&&!observed.After(c.ColdBefore):return Expired,nil
 case !observed.After(c.WarmBefore):return Cold,nil
 case !observed.After(c.FastBefore):return Warm,nil
 default:return Fast,nil
 }
}

// ClosedCohortTier returns the oldest eligible destination for an entire
// verified time range [start,end). It never authorizes deletion. A mixed-age
// cohort stays in the youngest required tier until all rows qualify.
func(c Cutoffs) ClosedCohortTier(start,end time.Time,verified bool)(Tier,error){
 if c.now.IsZero()||start.IsZero()||end.IsZero()||!start.Before(end)||end.After(c.now)||!verified{return "",errors.New("verified closed cohort required")}
 return c.ObservationTier(end)
}
