package sensorc1

// Shared PostgreSQL COPY conversion, timestamp precision and bounded row/byte
// helpers. Current relational A/B callers own connections and transactions.
import (
    "encoding/json"
    "errors"
    "fmt"
    "math"
    "math/big"
    "net"
    "net/netip"
    "regexp"
    "strconv"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
    "github.com/jackc/pgx/v5/pgtype"
)

const localCopyMaxRows = 4096

var localSocketPath = regexp.MustCompile("^/[A-Za-z0-9_./-]+$")
func localSupportedType(oid uint32)bool{
    switch oid{
    case pgtype.TextOID,pgtype.VarcharOID,pgtype.BPCharOID,
        pgtype.Int4OID,pgtype.Int8OID,pgtype.BoolOID,pgtype.UUIDOID,
        pgtype.TimestamptzOID,pgtype.InetOID,pgtype.MacaddrOID,pgtype.JSONBOID,pgtype.TextArrayOID,pgtype.NumericOID,pgtype.ByteaOID,pgtype.ByteaArrayOID,pgtype.InetArrayOID,pgtype.Int4ArrayOID:
        return true
    }
    return false
}

// PostgreSQL text timestamp input rounds to microseconds. Preserve the
// historical text COPY representation rather than truncating ns on binary
// encoding. Original nanosecond timestamps remain in observed_at_ns.
func localPGTime(t time.Time)time.Time{
    ns:=t.Nanosecond()
    us:=ns/1000
    rem:=ns%1000
    if rem>500 || (rem==500 && us%2!=0){us++}
    return time.Unix(t.Unix(),int64(us)*1000).UTC()
}

func localCopyValue(oid uint32,s string)(any,error){
    if s=="\\N"{return nil,nil}
    switch oid{
    case pgtype.TextOID,pgtype.VarcharOID,pgtype.BPCharOID:
        return s,nil
    case pgtype.Int4OID:
        n,err:=strconv.ParseInt(s,10,32);return int32(n),err
    case pgtype.Int8OID:
        return strconv.ParseInt(s,10,64)
    case pgtype.BoolOID:
        return strconv.ParseBool(s)
    case pgtype.UUIDOID:
        var u pgtype.UUID
        err:=u.Scan(s);return u,err
    case pgtype.TimestamptzOID:
        t,err:=time.Parse(time.RFC3339Nano,s);return localPGTime(t),err
    case pgtype.InetOID:
        return netip.ParseAddr(s)
    case pgtype.MacaddrOID:
        mac,err:=net.ParseMAC(s)
        if err==nil&&len(mac)!=6{return nil,errors.New("invalid macaddr length")}
        return mac,err
    case pgtype.JSONBOID:
        // Projection has already parsed the JSON. PostgreSQL still validates
        // JSONB when decoding the binary COPY payload.
        return json.RawMessage(s),nil
    default:return nil,fmt.Errorf("unsupported PostgreSQL COPY type %d",oid)
    }
}

// Bound conversion reuse to one original batch. Sensor/batch UUIDs and
// common network endpoints recur in thousands of rows. Do not cache
// unique JSON, ordinals or unbounded source data.
type localValueKey struct { oid uint32; value string }
type localValueCache map[localValueKey]any
func(c localValueCache) value(oid uint32,s string)(any,error){
    switch oid {
    case pgtype.UUIDOID,pgtype.InetOID,pgtype.MacaddrOID:
        key:=localValueKey{oid,s}
        if v,ok:=c[key];ok{return v,nil}
        v,err:=localCopyValue(oid,s)
        if err==nil&&len(c)<512{c[key]=v}
        return v,err
    default:return localCopyValue(oid,s)
    }
}

// Native cells never pass through decimal/time/address strings. Keep the
// historical NULL sentinel and exact integer bounds used by text COPY.
// A catalog/type mismatch must fail closed, not fall back to coercion.
func localNativeCopyValue(cache localValueCache,oid uint32,v any,relational ...bool)(any,error){
    switch x:=v.(type){
    case nil:return nil,nil
    case string:
        if len(relational)==1&&relational[0]{
            switch oid{case pgtype.TextOID,pgtype.VarcharOID,pgtype.BPCharOID:return x,nil}
        }
        return cache.value(oid,x)
    case bool:
        if oid==pgtype.BoolOID{return x,nil}
    case int:
        return localNativeCopyValue(cache,oid,int64(x))
    case int64:
        if oid==pgtype.Int8OID{return x,nil}
        if oid==pgtype.Int4OID&&x>=math.MinInt32&&x<=math.MaxInt32{return int32(x),nil}
    case uint64:
        if oid==pgtype.NumericOID{return pgtype.Numeric{Int:new(big.Int).SetUint64(x),Valid:true},nil}
        if x<=math.MaxInt64{return localNativeCopyValue(cache,oid,int64(x))}
    case []byte:
        if oid==pgtype.ByteaOID{if x==nil{return nil,nil};return x,nil}
    case [][]byte:
        if oid==pgtype.ByteaArrayOID{if x==nil{return nil,nil};return x,nil}
    case []netip.Addr:
        if oid==pgtype.InetArrayOID{if x==nil{return nil,nil};return x,nil}
    case []int32:
        if oid==pgtype.Int4ArrayOID{if x==nil{return nil,nil};return x,nil}
    case []string:
        if oid==pgtype.TextArrayOID{if x==nil{return nil,nil};return x,nil}
    case time.Time:
        if oid==pgtype.TimestamptzOID{return localPGTime(x),nil}
    case netip.Addr:
        if oid==pgtype.InetOID&&x.IsValid(){return x,nil}
    case net.HardwareAddr:
        if oid==pgtype.MacaddrOID&&len(x)==6{return x,nil}
    case json.RawMessage:
        if oid==pgtype.JSONBOID{return x,nil}
    }
    return nil,fmt.Errorf("invalid native projected value %T for PostgreSQL type %d",v,oid)
}

// Bound COPY by BOTH row count and conservative encoded byte estimate,
// independently of original batch count. Include field lengths and binary
// framing. No second large buffer or materialization is needed.
const localCopyMaxBytes = 16 << 20
func localCopyRowBytes(table *sensorsor.Columns,i int)int{
    n:=2+4*len(table.Names)
    if table.NativeRows!=nil{
        for _,v:=range table.NativeRows[i]{
            switch x:=v.(type){
            case nil:
            case string:n+=len(x)+32
            case json.RawMessage:n+=len(x)+1
            case []string: n+=32;for _,s:=range x{n+=len(s)+4}
            case []byte:n+=len(x)+32
            case [][]byte:n+=32;for _,b:=range x{n+=len(b)+4}
            case []netip.Addr:n+=32+32*len(x)
            case []int32:n+=32+8*len(x)
            default:n+=32
            }
        }
    }else{
        for _,s:=range table.Rows[i]{n+=len(s)+32}
    }
    return n
}
func localCopyChunkEnd(table *sensorsor.Columns,start int)(int,int,error){
    end,total:=start,0
    for end<table.RowCount()&&end-start<localCopyMaxRows{
        n:=localCopyRowBytes(table,end)
        if n>localCopyMaxBytes{return 0,0,errors.New("C1 local SQL: projected row exceeds COPY byte limit")}
        if total+n>localCopyMaxBytes{break}
        total+=n;end++
    }
    return end,total,nil
}

