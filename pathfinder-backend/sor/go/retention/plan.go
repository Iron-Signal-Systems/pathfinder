package retention

import (
 "errors"
 "fmt"
 "sort"
 "time"
)

// Cohort is a verified UTC time range, covering all related parent/child
// heaps, indexes and TOAST. The caller must discover its actual bounds and
// prove verification, completeness, and co-location before using the plan.
type Cohort struct {
 ID string
 Start, End time.Time
 Tier Tier
 Verified bool
 Complete bool
}

// Action is a non-executable maintenance decision. The executor must
// revalidate policy, cohort identity, range, verification, and membership
// under the appropriate database lock before making any changes.
type Action struct {
 CohortID string
 From, To Tier
 Start, End time.Time
}

type Plan struct {
 Actions []Action
 Blocked []string
}

func tierRank(t Tier) int {
 switch t {
 case Fast: return 1
 case Warm: return 2
 case Cold: return 3
 case Expired: return 4
 default: return 0
 }
}

// BuildPlan chooses a single destination for each closed cohort. It never
// moves a cohort backward after a retention increase, or interprets absent
// data as verification. Incomplete or open cohorts are reported as blocked.
// Ranges may overlap across independent families; ID must be globally unique.
func BuildPlan(c Cutoffs, cohorts []Cohort, limit int) (Plan,error) {
 var p Plan
 if c.now.IsZero() || limit<1 || limit>1000 {return p,errors.New("invalid retention planning bounds")}
 seen:=make(map[string]bool,len(cohorts))
 for _,v:=range cohorts{
  if v.ID==""||seen[v.ID]||tierRank(v.Tier)==0||v.Tier==Expired||v.Start.IsZero()||v.End.IsZero()||!v.Start.Before(v.End){
   return Plan{},errors.New("invalid or duplicate cohort identity")
  }
  seen[v.ID]=true
 }
 for _,v:=range cohorts{
  if v.End.After(c.now)||!v.Verified||!v.Complete{
   p.Blocked=append(p.Blocked,v.ID)
   continue
  }
  to,e:=c.ClosedCohortTier(v.Start,v.End,v.Verified);if e!=nil{return Plan{},fmt.Errorf("cohort %q: %w",v.ID,e)}
  if tierRank(to)<=tierRank(v.Tier){continue}
  p.Actions=append(p.Actions,Action{CohortID:v.ID,From:v.Tier,To:to,Start:v.Start.UTC(),End:v.End.UTC()})
 }
 // Reclaim expired data first, then oldest closed cohorts. Deterministic
 // ordering allows bounded maintenance and consistent restart decisions.
 sort.Slice(p.Actions,func(i,j int)bool{
  a,b:=p.Actions[i],p.Actions[j]
  if (a.To==Expired)!=(b.To==Expired){return a.To==Expired}
  if !a.End.Equal(b.End){return a.End.Before(b.End)}
  return a.CohortID<b.CohortID
 })
 sort.Strings(p.Blocked)
 if len(p.Actions)>limit{p.Actions=p.Actions[:limit]}
 return p,nil
}
