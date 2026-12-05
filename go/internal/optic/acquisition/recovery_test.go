package acquisition

import (
 "context"
 "errors"
 "os"
 "testing"
 "time"
)

func TestReceiptReplay(t *testing.T){
 r,c,_,j:=fixture(t);a:=Attempt{[16]byte{1},c,time.Now().UTC()};o:=Outcome{CompletedAt:a.StartedAt.Add(time.Second),FailureClass:"ACQUISITION_OR_CUSTODY_FAILED"};receipt:=TerminalReceipt{a,o}
 if e:=j.Begin(context.Background(),a);e!=nil{t.Fatal(e)};if e:=r.Receipts.Save(receipt);e!=nil{t.Fatal(e)};if e:=r.Receipts.Save(receipt);e!=nil{t.Fatal(e)}
 other:=receipt;other.Outcome.CompletedAt=other.Outcome.CompletedAt.Add(time.Second);if e:=r.Receipts.Save(other);e==nil{t.Fatal("replaced receipt")}
 if e:=r.Receipts.Replay(context.Background(),a.ID,j,func(context.Context,TerminalReceipt)error{return errors.New("unexpected artifact")});e!=nil{t.Fatal(e)};if !j.finished||j.outcome.FailureClass!=o.FailureClass{t.Fatal("missing replay")}
 p,e:=r.Receipts.path(a.ID);if e!=nil{t.Fatal(e)};if e=os.WriteFile(p,[]byte("{}"),0600);e!=nil{t.Fatal(e)};if _,e=r.Receipts.Load(a.ID);e==nil{t.Fatal("accepted corrupted receipt")}
}
