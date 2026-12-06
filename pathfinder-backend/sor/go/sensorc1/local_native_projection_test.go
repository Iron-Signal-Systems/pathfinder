package sensorc1

import (
    "encoding/json"
    "math"
    "reflect"
    "testing"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
    "github.com/jackc/pgx/v5/pgtype"
)

func TestNativePreparationKeepsEvidenceAndOriginalPayload(t *testing.T){
    for _,stream:=range []sensoringest.Stream{sensoringest.Observations,sensoringest.Conntrack,sensoringest.Identity,sensoringest.Health}{
        t.Run(string(stream),func(t *testing.T){
            original:=originalFor(stream)
            legacy,err:=Prepare(original.Input);if err!=nil{t.Fatal(err)}
            native,err:=prepare(original.Input,true);if err!=nil{t.Fatal(err)}
            if !native.Evidence.IsNative()||native.Evidence.Count!=legacy.Evidence.Count||
                native.PayloadSHA256!=legacy.PayloadSHA256||native.PayloadBytes!=legacy.PayloadBytes||
                !native.Evidence.First.Equal(legacy.Evidence.First)||!native.Evidence.Last.Equal(legacy.Evidence.Last)||
                len(native.Evidence.Tables)!=len(legacy.Evidence.Tables){
                t.Fatal("native original evidence metadata mismatch")
            }
            for name,want:=range legacy.Evidence.Tables{
                got:=native.Evidence.Tables[name]
                if got==nil||len(got.Rows)!=0||got.RowCount()!=len(want.Rows)||!reflect.DeepEqual(got.Names,want.Names){
                    t.Fatalf("native table %s differs",name)
                }
                for _,row:=range got.NativeRows{
                    if len(row)!=len(want.Names){t.Fatalf("bad native row width %s",name)}
                }
            }
            if _,err=json.Marshal(native);err==nil{t.Fatal("native evidence escaped into serialized handoff")}
            if err=ValidatePrepared(native);err==nil{t.Fatal("native evidence accepted by legacy validator")}
            if err=ValidatePrepared(legacy);err!=nil{t.Fatal(err)}
            if _,err=json.Marshal(legacy);err!=nil{t.Fatal(err)}
        })
    }
}

func TestNativeCopyIntegerAndNullBounds(t *testing.T){
    cache:=make(localValueCache)
    for _,tc:=range []struct{oid uint32;value,want any;invalid bool}{
        {pgtype.Int4OID,int(123),int32(123),false},
        {pgtype.Int4OID,int64(math.MaxInt32)+1,nil,true},
        {pgtype.Int8OID,uint64(math.MaxInt64),int64(math.MaxInt64),false},
        {pgtype.Int8OID,uint64(math.MaxInt64)+1,nil,true},
        {pgtype.BoolOID,true,true,false},
        {pgtype.TextOID,true,nil,true},
        {pgtype.TextOID,nil,nil,false},
        {pgtype.TextOID,"\\N",nil,false},
        {pgtype.TextOID,"not_known","not_known",false},
    }{
        got,err:=localNativeCopyValue(cache,tc.oid,tc.value)
        if (err!=nil)!=tc.invalid||!reflect.DeepEqual(got,tc.want){t.Fatalf("native %d %v: %v %v",tc.oid,tc.value,got,err)}
    }
}

func TestLocalCopyChunkRespectsBytesAndRows(t *testing.T){
    small:=&sensorsor.Columns{Names:[]string{"x"},NativeRows:make([][]any,localCopyMaxRows+1)}
    for i:=range small.NativeRows{small.NativeRows[i]=[]any{int64(i)}}
    end,n,err:=localCopyChunkEnd(small,0)
    if err!=nil||end!=localCopyMaxRows||n>localCopyMaxBytes{t.Fatalf("row limit: %d %d %v",end,n,err)}
    raw:=make(json.RawMessage,localCopyMaxBytes/3)
    large:=&sensorsor.Columns{Names:[]string{"raw"},NativeRows:[][]any{{raw},{raw},{raw},{raw}}}
    end,n,err=localCopyChunkEnd(large,0)
    if err!=nil||end!=2||n>localCopyMaxBytes{t.Fatalf("byte limit: %d %d %v",end,n,err)}
    end,n,err=localCopyChunkEnd(large,2)
    if err!=nil||end!=4||n>localCopyMaxBytes{t.Fatalf("remaining rows: %d %d %v",end,n,err)}
    tooLarge:=&sensorsor.Columns{Names:[]string{"raw"},NativeRows:[][]any{{make(json.RawMessage,localCopyMaxBytes)}}}
    if _,_,err=localCopyChunkEnd(tooLarge,0);err==nil{t.Fatal("oversize row allowed")}
}
