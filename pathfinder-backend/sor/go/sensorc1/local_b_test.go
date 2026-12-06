package sensorc1

import (
    "context"
    "errors"
    "sync/atomic"
    "testing"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

func TestLocalBJSONExactNumbersAndStructure(t *testing.T){
    for _,tc:=range []struct{a,b string;equal bool}{
        {`{"a":9007199254740993,"b":[1,2]}`,`{"b":[1.0,2e0],"a":9007199254740993}`,true},
        {`{"a":9007199254740993}`,`{"a":9007199254740992}`,false},
        {`{"a":[1,2]}`,`{"a":[2,1]}`,false},
        {`{"a":null}`,`{}`,false},
        {`{"a":1,"a":2}`,`{"a":2}`,true},
    }{
        equal,err:=localJSONEqual([]byte(tc.a),[]byte(tc.b))
        if err!=nil||equal!=tc.equal{t.Fatalf("%s vs %s: %t %v",tc.a,tc.b,equal,err)}
    }
}

type localBFake struct{
    failure error
    checks,closes *atomic.Int64
}
func(f *localBFake)VerifyCommitted(c context.Context,b sensorsor.BatchSQL,poll,maxWait time.Duration)error{
    return f.failure
}
func(f *localBFake)VerifyFinalCatalog(context.Context)error{f.checks.Add(1);return nil}
func(f *localBFake)Close(context.Context)error{f.closes.Add(1);return nil}

func TestLocalBStreamingReconcilesAndFailsClosed(t *testing.T){
    root,r:=localRosterFixture(t,sensoringest.Observations,true)
    options:=LocalBOptions{ReaderWorkers:2,MinSQLWorkers:3,SQLWorkers:3,Poll:time.Millisecond,MaxWait:time.Second}
    var checks,closes atomic.Int64
    result,err:=runLocalFrozenB(context.Background(),root,r,r.ManifestSHA256,options,nil,
        func(context.Context)(localBWorker,error){return &localBFake{checks:&checks,closes:&closes},nil})
    if err!=nil||result.VerifiedRecords!=1||result.VerifiedBatches!=1||checks.Load()!=3||closes.Load()!=3{
        t.Fatalf("B reconciliation: %+v err=%v checks=%d closes=%d",result,err,checks.Load(),closes.Load())
    }
    failure:=errors.New("injected readback mismatch")
    result,err=runLocalFrozenB(context.Background(),root,r,r.ManifestSHA256,options,nil,
        func(context.Context)(localBWorker,error){return &localBFake{checks:&checks,closes:&closes,failure:failure},nil})
    if !errors.Is(err,failure)||result.VerifiedRecords!=0||closes.Load()!=6{
        t.Fatalf("B failure: %+v err=%v closes=%d",result,err,closes.Load())
    }
}
