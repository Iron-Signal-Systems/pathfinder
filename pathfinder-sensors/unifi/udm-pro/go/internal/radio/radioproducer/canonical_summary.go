package radioproducer

import (
 "errors"
 "fmt"
 "time"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
)

// A lane is single-owner. Only exact canonical summaries cross the sink.
// A successful sink call must accept ownership of the entire summary.
// The managed writer supplies its existing durability/recovery semantics;
// the in-memory aggregation buffer itself is not crash-durable custody.
type summaryLane[T w.Facts] struct{
 aggregate *w.Aggregator[T]
 publish func(w.Record[T])error
 window int64
 hasWindow bool
 firstPending time.Time
 maxAge time.Duration
 acceptedReports,submittedReports,submittedRecords uint64
}
type SummaryStats struct{
 AcceptedReports,SubmittedReports,SubmittedRecords,PendingReports uint64
 PendingKeys,PendingKeyBytes int
}
func newSummaryLane[T w.Facts](limits w.Limits,maxAge time.Duration,publish func(w.Record[T])error)(*summaryLane[T],error){
 if publish==nil||maxAge<time.Second||maxAge>time.Hour{return nil,errors.New("invalid canonical summary lane")}
 a,e:=w.NewAggregator[T](limits);if e!=nil{return nil,e}
 return &summaryLane[T]{aggregate:a,publish:publish,maxAge:maxAge},nil
}
func(l *summaryLane[T]) stats()SummaryStats{
 return SummaryStats{AcceptedReports:l.acceptedReports,SubmittedReports:l.submittedReports,SubmittedRecords:l.submittedRecords,PendingReports:l.acceptedReports-l.submittedReports,PendingKeys:l.aggregate.Len(),PendingKeyBytes:l.aggregate.KeyBytes()}
}
func(l *summaryLane[T]) flush()error{
 e:=l.aggregate.Drain(func(r w.Record[T])error{
  if e:=l.publish(r);e!=nil{return e}
  l.submittedRecords++;l.submittedReports+=uint64(r.Count);return nil
 })
 if l.aggregate.Len()==0{l.firstPending=time.Time{};l.hasWindow=false}
 return e
}
func(l *summaryLane[T]) tick(now time.Time)error{
 if !l.firstPending.IsZero()&&now.Sub(l.firstPending)>=l.maxAge{return l.flush()}
 return nil
}
func(l *summaryLane[T]) add(now time.Time,r w.Record[T])error{
 if e:=w.Validate(r,"");e!=nil{return e}
 if l.hasWindow&&l.window!=r.WindowStartNS{if e:=l.flush();e!=nil{return e}}
 if e:=l.tick(now);e!=nil{return e}
 e:=l.aggregate.Add(r)
 if errors.Is(e,w.ErrCapacity)||errors.Is(e,w.ErrOverflow){
  if l.aggregate.Len()==0{return fmt.Errorf("canonical report cannot fit configured lane: %w",e)}
  if e=l.flush();e!=nil{return e}
  e=l.aggregate.Add(r)
 }
 if e!=nil{return e}
 l.acceptedReports+=uint64(r.Count)
 if !l.hasWindow{l.window=r.WindowStartNS;l.hasWindow=true;l.firstPending=now}
 return nil
}
