package acquisition

import (
 "context"
 "crypto/sha256"
 "encoding/hex"
 "io"
 "path/filepath"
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

func TestArtifactReplay(t *testing.T){
 r,c,_,j:=fixture(t);ctx:=context.Background();a:=Attempt{[16]byte{2},c,time.Now().UTC()}
 if e:=j.Begin(ctx,a);e!=nil{t.Fatal(e)}
 artifact,e:=r.Store.Preserve(ctx,1024,2048,func(w io.Writer)(int64,[32]byte,error){n,e:=io.WriteString(w,"fixture");return int64(n),sha256.Sum256([]byte("fixture")),e});if e!=nil{t.Fatal(e)}
 receipt:=TerminalReceipt{a,Outcome{CompletedAt:a.StartedAt.Add(time.Second),Artifact:&artifact}}
 if e=r.Receipts.Save(receipt);e!=nil{t.Fatal(e)}
 verify:=func(ctx context.Context,v TerminalReceipt)error{return r.Store.VerifyReceipt(ctx,*v.Outcome.Artifact)}
 if e=r.Receipts.Replay(ctx,a.ID,j,verify);e!=nil||!j.finished{t.Fatal(e)}
 p:=filepath.Join(r.Store.ArtifactDir,hex.EncodeToString(artifact.SHA256[:])+".zst");if e=os.WriteFile(p,[]byte("corrupt"),0600);e!=nil{t.Fatal(e)}
 j.finished=false;if e=r.Receipts.Replay(ctx,a.ID,j,verify);e==nil||j.finished{t.Fatal("registered corrupted artifact")}
}
