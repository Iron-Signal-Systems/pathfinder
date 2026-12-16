package sensorc1

import (
    "context"
    "sync/atomic"
    "testing"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

func TestLocalWorkerCeilingsOneTo32(t *testing.T){
    root,r:=localRosterFixture(t,sensoringest.Observations,true)
    ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
    var checks,closes atomic.Int64
    factory:=func(context.Context)(localBWorker,error){return &localBFake{checks:&checks,closes:&closes},nil}
    o:=LocalBOptions{ReaderWorkers:32,PreparationWorkers:32,MinSQLWorkers:1,SQLWorkers:32,Poll:time.Millisecond,MaxWait:time.Second}
    result,err:=runLocalFrozenB(ctx,root,r,r.ManifestSHA256,o,nil,factory)
    if err!=nil||result.VerifiedRecords!=1||result.Source.LocalReaderWorkers!=1||
        result.PeakWorkers!=1||result.WorkersOpened!=1||checks.Load()!=1||closes.Load()!=1{
        t.Fatalf("small workload should stay at minimum despite 32 ceiling: %+v err=%v",result,err)
    }
    invalid:=[]LocalBOptions{o,o,o,o}
    invalid[0].ReaderWorkers=33;invalid[1].PreparationWorkers=33;invalid[2].SQLWorkers=33;invalid[3].MinSQLWorkers=33
    for _,bad:=range invalid{
        if _,err:=runLocalFrozenB(ctx,root,r,r.ManifestSHA256,bad,nil,factory);err==nil{t.Fatalf("invalid B bounds admitted: %+v",bad)}
    }
    if _,err:=streamLocalFrozenParallel(ctx,root,r,r.ManifestSHA256,32,33,true,func(sensorsor.BatchSQL)error{return nil});err==nil{
        t.Fatal("source preparation ceiling above 32 admitted")
    }
}
