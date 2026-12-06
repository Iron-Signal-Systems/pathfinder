package providers

import("errors";"time")

type FreshnessState string
const (
 Fresh FreshnessState="FRESH"
 Stale FreshnessState="STALE"
 Unverified FreshnessState="UNVERIFIED"
)
type Freshness struct{Retrieval,Release FreshnessState}
// EvaluateFreshness separates retrieval health from provider release age.
// A recent download does not refresh the generation time. A calendar-only
// dateAdded or a local file mtime is not a provider release timestamp.
func EvaluateFreshness(now,retrieved time.Time,released *time.Time,maxRetrievalAge,maxReleaseAge time.Duration)(Freshness,error){
 out:=Freshness{Unverified,Unverified}
 if now.IsZero()||maxRetrievalAge<=0||maxReleaseAge<=0{return out,errors.New("invalid freshness policy")}
 classify:=func(t time.Time,age time.Duration)FreshnessState{
  if t.IsZero()||t.After(now){return Unverified}
  if now.Sub(t)>age{return Stale}
  return Fresh
 }
 out.Retrieval=classify(retrieved,maxRetrievalAge)
 if released!=nil{out.Release=classify(*released,maxReleaseAge);if !retrieved.IsZero()&&released.After(retrieved){out.Release=Unverified}}
 return out,nil
}
