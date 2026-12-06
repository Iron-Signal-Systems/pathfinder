package acquisition

import (
 "bytes"
 "context"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "os"
 "strings"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/custody"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/scheduler"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/source"
)

// ScheduleState is read from the durable journal, never inferred from wall time.
type ScheduleState struct {
 NextDue time.Time
 ActiveID [16]byte
}
type RecoveryJournal interface {
 Journal
 Schedule(context.Context, source.Collection)(ScheduleState,error)
}
type BlockedCollection struct { Key, Reason string }
type RecoveryReport struct {
 Ready []scheduler.Collection
 Blocked []BlockedCollection
 Replayed, TemporaryReceipts int
}

// retire removes only an exact local terminal receipt whose database registration
// was acknowledged. The durable database history and artifact remain intact.
// Caller must own this attempt exclusively. No age-based deletion is allowed.
func(s ReceiptStore)retire(r TerminalReceipt)error{
 old,err:=s.Load(r.Attempt.ID);if err!=nil{return err}
 a,err:=json.Marshal(old);if err!=nil{return err}
 b,err:=json.Marshal(r);if err!=nil{return err}
 if !bytes.Equal(a,b){return errors.New("terminal receipt changed")}
 path,err:=s.path(r.Attempt.ID);if err!=nil{return err}
 if err=os.Remove(path);err!=nil{return err}
 return s.sync()
}

func collectionKey(c source.Collection)string{return c.Provider+"/"+c.Key}

// Recover is a bounded startup pass. The supervisor must first prove exclusive
// ownership, stop old workers and prevent dispatch for the whole pass. It does
// not automatically clear active slots lacking receipts or delete orphan artifacts.
// A malformed or unclassifiable receipt stops startup rather than guessing ownership.
func Recover(ctx context.Context,receipts ReceiptStore,store custody.Store,j RecoveryJournal,collections []source.Collection,adapters []source.Adapter,maxEntries int)(RecoveryReport,error){
 var report RecoveryReport
 if j==nil||maxEntries<1||maxEntries>65536{return report,errors.New("invalid recovery parameters")}
 if err:=source.Validate(collections,adapters);err!=nil{return report,err}
 if _,err:=receipts.path([16]byte{1});err!=nil{return report,err}
 dir,err:=os.Open(receipts.Dir);if err!=nil{return report,err}
 entries,err:=dir.ReadDir(maxEntries+1);closeErr:=dir.Close()
 if err!=nil&&err!=io.EOF{return report,err};if closeErr!=nil{return report,closeErr}
 if len(entries)>maxEntries{return report,errors.New("receipt recovery bound exceeded")}
 blocked:=make(map[string]string)
 for _,entry:=range entries{
  if err=ctx.Err();err!=nil{return report,err}
  name:=entry.Name()
  if strings.HasPrefix(name,".receipt-")&&entry.Type().IsRegular(){report.TemporaryReceipts++;continue}
  if len(name)!=37||!strings.HasSuffix(name,".json"){return report,errors.New("unexpected receipt directory entry")}
  decoded,e:=hex.DecodeString(strings.TrimSuffix(name,".json"));if e!=nil||len(decoded)!=16||hex.EncodeToString(decoded)+".json"!=name{return report,errors.New("invalid receipt filename")}
  var id [16]byte;copy(id[:],decoded)
  receipt,e:=receipts.Load(id);if e!=nil{return report,e}
  key:=collectionKey(receipt.Attempt.Collection)
  if receipt.Outcome.Artifact!=nil{e=store.VerifyReceipt(ctx,*receipt.Outcome.Artifact)}
  if e==nil{e=j.Finish(ctx,receipt.Attempt,receipt.Outcome)}
  if e!=nil{blocked[key]="RECEIPT_REPLAY_FAILED";continue}
  report.Replayed++
  if e=receipts.retire(receipt);e!=nil{blocked[key]="RECEIPT_CLEANUP_PENDING"}
 }
 for _,c:=range collections{
  if err=ctx.Err();err!=nil{return report,err}
  if !c.Enabled{continue};key:=collectionKey(c)
  if reason,ok:=blocked[key];ok{report.Blocked=append(report.Blocked,BlockedCollection{key,reason});delete(blocked,key);continue}
  if c.CredentialRef!=""{report.Blocked=append(report.Blocked,BlockedCollection{key,"CREDENTIAL_UNSUPPORTED"});continue}
  state,e:=j.Schedule(ctx,c)
  if e!=nil||state.NextDue.IsZero(){report.Blocked=append(report.Blocked,BlockedCollection{key,"SCHEDULE_UNAVAILABLE"});continue}
  if state.ActiveID!=[16]byte{}{report.Blocked=append(report.Blocked,BlockedCollection{key,"ACTIVE_ATTEMPT_NEEDS_RECONCILIATION"});continue}
  report.Ready=append(report.Ready,scheduler.Collection{Key:key,Interval:time.Duration(c.ScheduleSeconds)*time.Second,Retry:time.Duration(c.RetrySeconds)*time.Second,Due:state.NextDue})
 }
 // Retain failures even for previously configured collections.
 for key,reason:=range blocked{report.Blocked=append(report.Blocked,BlockedCollection{key,reason})}
 return report,nil
}
