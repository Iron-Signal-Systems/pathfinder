package sensorc1

import (
    "fmt"
    "testing"
)

func TestLocalReadyByteBudgetNotRecordCeiling(t *testing.T){
    s:=&localReadySegment{pending:map[string]localReadyBatch{}}
    var ready []localReadyBatch
    for i:=0;i<1025;i++{
        b:=LocalFrozenBatch{UUID:fmt.Sprintf("original-%d",i),Bytes:FrozenChunkBytes,Records:FrozenChunkRecords}
        s.Batches=append(s.Batches,b)
        s.pending[b.UUID]=localReadyBatch{LocalFrozenBatch:b,start:int64(i*FrozenChunkRecords+1)}
        ready=append(ready,s.pending[b.UUID])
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
    j=localReadyTake(s,ready[:1],localReadyMaxBytes,localReadyMaxBytes)
    if len(j.batches)!=1||j.bytes!=FrozenChunkBytes{t.Fatal("partial ready group failed immediate dispatch")}
    // A dynamic share distributes existing work, not an enforced fixed
    // record or byte group size. A whole original may exceed the share.
    j=localReadyTake(s,ready,localReadyMaxBytes,1)
    if len(j.batches)!=1||j.bytes!=FrozenChunkBytes{t.Fatal("fair share split an original")}
}

func TestLocalReadyQueuesSparseOrderingAndCredits(t *testing.T){
    s1:=&localReadySegment{pending:map[string]localReadyBatch{}}
    s2:=&localReadySegment{pending:map[string]localReadyBatch{}}
    pending:=map[string]*localReadySegment{}
    for i:=0;i<100;i++{
        id:=fmt.Sprintf("s1-%d",i)
        s1.pending[id]=localReadyBatch{LocalFrozenBatch:LocalFrozenBatch{UUID:id,Bytes:100,Records:1},start:int64(i+1)}
        pending[id]=s1
    }
    s2.pending["s2"]=localReadyBatch{LocalFrozenBatch:LocalFrozenBatch{UUID:"s2",Bytes:50,Records:1},start:1}
    pending["s2"]=s2
    queues,n,err:=localReadyQueues([]*localReadySegment{s1,s2},map[string]bool{"s1-99":true,"s1-3":true,"s2":true},pending)
    if err!=nil||n!=250||len(queues)!=2||queues[0].segment!=s1||queues[1].segment!=s2||len(queues[0].batches)!=2{
        t.Fatalf("unexpected sparse ready queues: %v %d %v",queues,n,err)
    }
    q:=queues[0]
    if q.batches[0].UUID!="s1-3"||q.batches[1].UUID!="s1-99"{t.Fatal("ready originals not in source ordinal order")}
    j:=localReadyTake(q.segment,q.batches,100,1)
    if len(j.batches)!=1||j.batches[0].UUID!="s1-3"||j.bytes!=100{t.Fatal("incorrect first original assignment")}
    j=localReadyTake(q.segment,q.batches[1:],100,1)
    if len(j.batches)!=1||j.batches[0].UUID!="s1-99"||j.bytes!=100{t.Fatal("incorrect remaining original assignment")}
    if _,_,err=localReadyQueues([]*localReadySegment{s1,s2},map[string]bool{"unknown":true},pending);err==nil{t.Fatal("accepted unknown durable identity")}
    b:=s2.pending["s2"];b.Bytes=0;s2.pending["s2"]=b
    if _,_,err=localReadyQueues([]*localReadySegment{s1,s2},map[string]bool{"s2":true},pending);err==nil{t.Fatal("accepted zero byte original")}
}
