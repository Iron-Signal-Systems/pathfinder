package sensorc1

import (
    "context"
    "testing"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

func TestLocalFrozenPreparationCeiling(t *testing.T){
    root,r:=localRosterFixture(t,sensoringest.Observations,true)
    ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
    if _,err:=streamLocalFrozenParallel(ctx,root,r,r.ManifestSHA256,32,33,true,func(sensorsor.BatchSQL)error{return nil});err==nil{
        t.Fatal("source preparation ceiling above 32 admitted")
    }
}
