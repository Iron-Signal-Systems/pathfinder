package sensorc1

import (
    "context"
    "errors"
    "testing"
    "time"
)

func TestSourceCreditsReserveBeforePreparationAndReleaseAfterCommit(t *testing.T){
    credits:=newLocalSourceCredits(10,100)
    ctx,cancel:=context.WithTimeout(context.Background(),time.Second);defer cancel()
    if err:=credits.reserve(ctx,6,60);err!=nil{t.Fatal(err)}
    done:=make(chan error,1)
    go func(){done<-credits.reserve(ctx,5,50)}()
    select{case err:=<-done:t.Fatalf("admitted beyond shared budget: %v",err);case <-time.After(30*time.Millisecond):}
    if err:=credits.release(6,60);err!=nil{t.Fatal(err)}
    select{case err:=<-done:if err!=nil{t.Fatal(err)};case <-ctx.Done():t.Fatal("commit did not unblock preparation")}
    if err:=credits.release(5,50);err!=nil{t.Fatal(err)}
    n,b,pn,pb:=credits.snapshot()
    if n!=0||b!=0||pn!=6||pb!=60{t.Fatalf("credit mismatch: %d %d %d %d",n,b,pn,pb)}
    if err:=credits.release(1,1);err==nil{t.Fatal("over-release accepted")}
    if err:=credits.reserve(ctx,11,1);err==nil{t.Fatal("oversized original accepted")}
    if err:=credits.reserve(ctx,10,100);err!=nil{t.Fatal(err)}
    short,stop:=context.WithTimeout(ctx,20*time.Millisecond);defer stop()
    if err:=credits.reserve(short,1,1);!errors.Is(err,context.DeadlineExceeded){t.Fatalf("blocked cancellation: %v",err)}
    if err:=credits.release(10,100);err!=nil{t.Fatal(err)}
}
