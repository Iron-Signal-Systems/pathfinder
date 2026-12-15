package wirelessv1

import (
	"encoding/json"
	"errors"
)

var (
	ErrCapacity = errors.New("wireless aggregation capacity: flush and retry")
	ErrOverflow = errors.New("wireless aggregation arithmetic overflow: flush and retry")
)

type Limits struct {
	MaxEntries int
	MaxKeyBytes int
}
type summary struct {
	first,last,count int64
	rssi,tx *Measurement
}
type entry struct {
	key string
	value summary
}

// Aggregator is single-owner. It retains only canonical exact keys and
// bounded summaries, no borrowed caller pointers and no per-report list.
// Limits bound retained key bytes and cardinality, not total Go RSS.
type Aggregator[T Facts] struct {
	limits Limits
	keys map[string]int
	entries []entry
	keyBytes int
}
func NewAggregator[T Facts](limits Limits)(*Aggregator[T],error){
	if limits.MaxEntries<1||limits.MaxEntries>1_000_000||limits.MaxKeyBytes<1||limits.MaxKeyBytes>1<<30{return nil,ErrInvalid}
	return &Aggregator[T]{limits:limits,keys:make(map[string]int)},nil
}
func (a *Aggregator[T]) Len()int{return len(a.entries)}
func (a *Aggregator[T]) KeyBytes()int{return a.keyBytes}
func copyMeasurement(v *Measurement)*Measurement{if v==nil{return nil};m:=*v;return &m}
func combine(x,y *Measurement)(*Measurement,error){
	if x==nil{return copyMeasurement(y),nil}
	if y==nil{return copyMeasurement(x),nil}
	n,ok:=add(x.Count,y.Count);if !ok{return nil,ErrOverflow}
	s,ok:=add(x.SumDBM,y.SumDBM);if !ok{return nil,ErrOverflow}
	return &Measurement{Count:n,MinimumDBM:min(x.MinimumDBM,y.MinimumDBM),MaximumDBM:max(x.MaximumDBM,y.MaximumDBM),SumDBM:s},nil
}

// Add accepts a validated source record or summary. Nonrepeatable event
// records are never aggregated, even with identical timestamps and facts.
// On error neither caller nor existing aggregation state is mutated.
// A caller must flush/retry capacity errors or explicitly account for loss.
func (a *Aggregator[T]) Add(r Record[T])error{
	if _,err:=Encode(r);err!=nil{return err}
	s:=summary{r.FirstNS,r.LastNS,r.Count,copyMeasurement(r.RSSI),copyMeasurement(r.TxPower)}
	r.FirstNS=0;r.LastNS=0;r.Count=0;r.RSSI=nil;r.TxPower=nil
	raw,err:=json.Marshal(r);if err!=nil{return err}
	key:=string(raw)
	if !individual(r.Kind){
		if i,ok:=a.keys[key];ok{
			old:=a.entries[i].value
			n,ok:=add(old.count,s.count);if !ok{return ErrOverflow}
			rssi,e:=combine(old.rssi,s.rssi);if e!=nil{return e}
			tx,e:=combine(old.tx,s.tx);if e!=nil{return e}
			a.entries[i].value=summary{min(old.first,s.first),max(old.last,s.last),n,rssi,tx}
			return nil
		}
	}
	if len(a.entries)>=a.limits.MaxEntries||len(key)>a.limits.MaxKeyBytes-a.keyBytes{return ErrCapacity}
	if !individual(r.Kind){a.keys[key]=len(a.entries)}
	a.entries=append(a.entries,entry{key,s})
	a.keyBytes+=len(key)
	return nil
}

// Drain publishes in first-insertion order. Successful callbacks transfer
// ownership of an entire summary; failed/unvisited entries remain intact.
// Callback must return nil ONLY after durable publication. A callback with
// uncertain durability needs external custody reconciliation before retry.
// No reentrant use or concurrent mutation; crash durability belongs to
// the producer spool, not this in-memory helper.
func (a *Aggregator[T]) Drain(publish func(Record[T])error)error{
	if publish==nil{return ErrInvalid}
	done:=0
	defer func(){
		if done==0{return}
		copy(a.entries,a.entries[done:])
		clear(a.entries[len(a.entries)-done:])
		a.entries=a.entries[:len(a.entries)-done]
		clear(a.keys)
		for i,e:=range a.entries{
			var r Record[T]
			// Keys were generated exclusively from typed structs.
			if err:=json.Unmarshal([]byte(e.key),&r);err!=nil{panic("wireless internal key corruption")}
			if !individual(r.Kind){a.keys[e.key]=i}
		}
		if len(a.entries)==0{a.entries=nil;a.keys=make(map[string]int)}
	}()
	for _,e:=range a.entries{
		var r Record[T]
		if err:=json.Unmarshal([]byte(e.key),&r);err!=nil{return err}
		s:=e.value
		r.FirstNS=s.first;r.LastNS=s.last;r.Count=s.count;r.RSSI=copyMeasurement(s.rssi);r.TxPower=copyMeasurement(s.tx)
		if err:=publish(r);err!=nil{return err}
		a.keyBytes-=len(e.key)
		done++
	}
	return nil
}
