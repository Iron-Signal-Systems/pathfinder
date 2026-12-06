// Package scheduler coordinates independent collection deadlines in one runtime.
package scheduler

import (
 "errors"
 "sort"
 "sync"
 "time"
)

// Collection holds a validated schedule and a restored or initial due time.
// Disabled collections must not be supplied by the caller.
type Collection struct {
 Key string
 Interval, Retry time.Duration
 Due time.Time
}
type Lease struct { Key string; serial uint64; owner *Scheduler }
type entry struct { Collection; active uint64; started time.Time }
// Scheduler is an in-memory dispatcher, not a durable checkpoint authority.
// The caller must recover unfinished attempts and persist outcomes separately.
type Scheduler struct {
 mu sync.Mutex
 entries map[string]*entry
 limit, maximum, running int
 serial uint64
}
func New(collections []Collection, limit int) (*Scheduler,error) {
 if limit<1 || limit>16 || len(collections)>128 { return nil,errors.New("invalid scheduler bounds") }
 s:=&Scheduler{entries:make(map[string]*entry,len(collections)),limit:limit,maximum:limit}
 for _,c:=range collections {
  if c.Key=="" || c.Due.IsZero() || c.Interval<time.Minute || c.Interval>30*24*time.Hour || c.Retry<time.Second || c.Retry>c.Interval {return nil,errors.New("invalid collection schedule")}
  if _,ok:=s.entries[c.Key];ok{return nil,errors.New("duplicate collection schedule")}
  s.entries[c.Key]=&entry{Collection:c}
 }
 return s,nil
}
// SetLimit changes dispatch concurrency without cancelling in-flight work.
// Zero pauses new dispatch; the initial configured maximum remains enforced.
func(s *Scheduler)SetLimit(limit int)error{
 if limit<0 || limit>s.maximum{return errors.New("invalid dispatch limit")}
 s.mu.Lock();defer s.mu.Unlock();s.limit=limit;return nil
}
// Take leases due collections oldest-first; stable key ordering breaks ties.
// Concurrent callers cannot lease the same collection twice.
func(s *Scheduler)Take(now time.Time)[]Lease{
 s.mu.Lock();defer s.mu.Unlock()
 slots:=s.limit-s.running;if slots<=0||now.IsZero(){return nil}
 due:=make([]*entry,0,len(s.entries))
 for _,e:=range s.entries{if e.active==0&&!e.Due.After(now){due=append(due,e)}}
 sort.Slice(due,func(i,j int)bool{if due[i].Due.Equal(due[j].Due){return due[i].Key<due[j].Key};return due[i].Due.Before(due[j].Due)})
 if len(due)>slots{due=due[:slots]}
 out:=make([]Lease,0,len(due))
 for _,e:=range due{if s.serial==^uint64(0){break};s.serial++;e.active=s.serial;e.started=now;s.running++;out=append(out,Lease{e.Key,e.active,s})}
 return out
}
// Complete accepts only the currently active lease. Success must mean the
// caller has durably registered custody, not simply completed an HTTP request.
// Next due is based on completion time, preventing catch-up bursts.
func(s *Scheduler)Complete(lease Lease, finished time.Time, success bool)(time.Time,error){
 s.mu.Lock();defer s.mu.Unlock()
 e:=s.entries[lease.Key];if e==nil||lease.owner!=s||lease.serial==0||e.active!=lease.serial||finished.IsZero()||finished.Before(e.started){return time.Time{},errors.New("invalid or stale lease completion")}
 delay:=e.Retry;if success{delay=e.Interval};e.Due=finished.Add(delay);e.active=0;e.started=time.Time{};s.running--;return e.Due,nil
}
// NextWake returns no timer when dispatch is paused, full or empty. The
// caller should wake on completion, capacity changes or shutdown instead.
func(s *Scheduler)NextWake()(time.Time,bool){
 s.mu.Lock();defer s.mu.Unlock();if s.running>=s.limit{return time.Time{},false}
 var next time.Time;for _,e:=range s.entries{if e.active==0&&(next.IsZero()||e.Due.Before(next)){next=e.Due}}
 return next,!next.IsZero()
}

// Resolve releases a lease with an authoritative next-due time. A zero due
// removes the collection from dispatch until a new recovery pass. It is not
// a database schedule mutation.
func(s *Scheduler)Resolve(lease Lease,due time.Time)error{
 s.mu.Lock();defer s.mu.Unlock()
 e:=s.entries[lease.Key];if e==nil||lease.owner!=s||lease.serial==0||e.active!=lease.serial{return errors.New("invalid or stale lease resolution")}
 s.running--
 if due.IsZero(){delete(s.entries,lease.Key);return nil}
 e.Due=due;e.active=0;e.started=time.Time{};return nil
}
// Pending reports due work independently of the current worker limit.
func(s *Scheduler)Pending(now time.Time)bool{
 s.mu.Lock();defer s.mu.Unlock()
 for _,e:=range s.entries{if e.active==0&&!e.Due.After(now){return true}}
 return false
}
