package sensorc1

import (
    "fmt"
    "testing"
)

func TestLocalReadyByteBudgetNotRecordCeiling(t *testing.T){
    s:=&localReadySegment{pending:map[string]localReadyBatch{}}
    ready:=map[string]bool{}
    for i:=0;i<1025;i++{
        b:=LocalFrozenBatch{UUID:fmt.Sprintf("original-%d",i),Bytes:FrozenChunkBytes,Records:FrozenChunkRecords}
        s.Batches=append(s.Batches,b)
        s.pending[b.UUID]=localReadyBatch{LocalFrozenBatch:b,start:int64(i*FrozenChunkRecords+1)}
        ready[b.UUID]=true
    }
    // Synthetic roster metadata only: no large source allocation.
    j:=localReadyTake(s,ready,localReadyMaxBytes,localReadyMaxBytes)
    if j.bytes!=4<<30||len(j.batches)!=1024||j.records<=250000{
        t.Fatalf("byte ceiling or unintended record limit: bytes=%d batches=%d records=%d",j.bytes,len(j.batches),j.records)
    }
    // No split original and no requirement to fill a group.
    if j=localReadyTake(s,ready,int64(FrozenChunkBytes)-1,localReadyMaxBytes);len(j.batches)!=0{
        t.Fatal("overspent shared remaining byte credit")
    }
    j=localReadyTake(s,map[string]bool{s.Batches[0].UUID:true},localReadyMaxBytes,localReadyMaxBytes)
    if len(j.batches)!=1||j.bytes!=FrozenChunkBytes{t.Fatal("partial ready group failed immediate dispatch")}
    // A dynamic share distributes existing work, not an enforced fixed
    // record or byte group size. A whole original may exceed the share.
    j=localReadyTake(s,ready,localReadyMaxBytes,1)
    if len(j.batches)!=1||j.bytes!=FrozenChunkBytes{t.Fatal("fair share split an original")}
}
