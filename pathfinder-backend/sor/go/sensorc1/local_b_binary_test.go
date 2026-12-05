package sensorc1

import (
    "encoding/json"
    "net"
    "net/netip"
    "testing"
    "time"

    "github.com/jackc/pgx/v5/pgtype"
)

func TestLocalBDirectBinaryComparisonMatchesPGX(t *testing.T){
    types:=pgtype.NewMap()
    var id pgtype.UUID
    if err:=id.Scan("11111111-2222-4333-8444-555555555555");err!=nil{t.Fatal(err)}
    for _,tc:=range []struct{oid uint32;value any}{
        {pgtype.TextOID,""},{pgtype.TextOID,"Unicode: 世界"},
        {pgtype.VarcharOID,"example.org"},{pgtype.BPCharOID,"x "},
        {pgtype.Int4OID,int32(-2147483648)},{pgtype.Int4OID,int32(2147483647)},
        {pgtype.Int8OID,int64(-9223372036854775808)},{pgtype.Int8OID,int64(9223372036854775807)},
        {pgtype.BoolOID,true},{pgtype.BoolOID,false},{pgtype.UUIDOID,id},
        {pgtype.TimestamptzOID,time.Date(2026,11,20,10,0,0,123456000,time.UTC)},
        {pgtype.InetOID,netip.MustParseAddr("192.0.2.10")},
        {pgtype.InetOID,netip.MustParseAddr("2001:db8::1")},
        {pgtype.MacaddrOID,net.HardwareAddr{1,2,3,4,5,6}},
    }{
        encoded,err:=types.Encode(tc.oid,pgtype.BinaryFormatCode,tc.value,make([]byte,0,128))
        if err!=nil{t.Fatalf("encode %d: %v",tc.oid,err)}
        equal,scratch,err:=localBEqualCell(types,tc.oid,tc.value,encoded,make([]byte,0,128))
        if err!=nil||!equal{t.Fatalf("valid binary %d: equal=%v err=%v",tc.oid,equal,err)}
        if len(encoded)>0{
            bad:=append([]byte(nil),encoded...);bad[len(bad)-1]^=1
            equal,_,err=localBEqualCell(types,tc.oid,tc.value,bad,scratch)
            if err!=nil||equal{t.Fatalf("altered binary %d accepted: %v",tc.oid,err)}
        }
        equal,_,err=localBEqualCell(types,tc.oid,tc.value,nil,scratch)
        if err!=nil||equal{t.Fatalf("nonnull value accepted as null: %d",tc.oid)}
    }
    equal,_,err:=localBEqualCell(types,pgtype.TextOID,nil,nil,nil)
    if err!=nil||!equal{t.Fatal("SQL NULL did not compare equal")}
    equal,_,err=localBEqualCell(types,pgtype.TextOID,nil,[]byte{},nil)
    if err!=nil||equal{t.Fatal("empty text compared equal to SQL NULL")}
}

func TestLocalBDirectJSONBSemantics(t *testing.T){
    types:=pgtype.NewMap()
    for _,tc:=range []struct{source,actual string;equal bool;invalid bool}{
        {`{"n":9007199254740993,"s":"\u0061","x":[true,null]}`,`{"s":"a","x":[true,null],"n":9007199254740993.0}`,true,false},
        {`{"x":1,"x":2}`,`{"x":2}`,true,false},
        {`{"x":[true,false]}`,`{"x":[false,true]}`,false,false},
        {`{"x":null}`,`{}`,false,false},
        {`{"x":1}`,`{"x":"1"}`,false,false},
        {`{"x":9007199254740993}`,`{"x":9007199254740992}`,false,false},
        {`{"x":1}`,`{"x":1} {}`,false,true},
        {`{"x":1}`,"{\"x\":1}\u00a0",false,true},
    }{
        equal,_,err:=localBEqualCell(types,pgtype.JSONBOID,json.RawMessage(tc.source),append([]byte{1},tc.actual...),nil)
        if equal!=tc.equal||(err!=nil)!=tc.invalid{t.Fatalf("source=%s actual=%s equal=%v err=%v",tc.source,tc.actual,equal,err)}
    }
    if _,_,err:=localBEqualCell(types,pgtype.JSONBOID,json.RawMessage("{}"),[]byte{2,'{','}'},nil);err==nil{t.Fatal("invalid JSONB version accepted")}
}
