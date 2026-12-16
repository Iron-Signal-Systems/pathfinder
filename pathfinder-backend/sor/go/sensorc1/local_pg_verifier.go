package sensorc1

// Ordered readback and exact binary PostgreSQL comparison shared by native B
// and isolated regression fixtures. The relational stage owns its SQL snapshot.
import (
    "bytes"
    "encoding/binary"
    "encoding/json"
    "errors"
    "fmt"
    "math/big"
    "strings"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
    "github.com/jackc/pgx/v5"
    "github.com/jackc/pgx/v5/pgtype"
)

// Exact PostgreSQL jsonb semantics: object key order and whitespace are
// immaterial, array order matters, and equal decimal numbers compare equal.
// The server validates the stored JSONB; use arbitrary precision rather
// than converting evidence numbers to float64.
func localJSONEqual(a,b []byte)(bool,error){
    if bytes.Equal(a,b){return true,nil}
    decode:=func(raw []byte)(any,error){
        d:=json.NewDecoder(bytes.NewReader(raw));d.UseNumber()
        var x any
        if err:=d.Decode(&x);err!=nil{return nil,err}
        if len(bytes.Trim(raw[d.InputOffset():]," \t\r\n"))!=0{return nil,errors.New("C1 local B: trailing JSON value")}
        return x,nil
    }
    x,err:=decode(a);if err!=nil{return false,err}
    y,err:=decode(b);if err!=nil{return false,err}
    return localJSONValueEqual(x,y),nil
}
func localJSONValueEqual(a,b any)bool{
    switch x:=a.(type){
    case json.Number:
        y,ok:=b.(json.Number);if !ok{return false}
        if x==y{return true}
        l,ok:=new(big.Rat).SetString(string(x));if !ok{return false}
        r,ok:=new(big.Rat).SetString(string(y));return ok&&l.Cmp(r)==0
    case []any:
        y,ok:=b.([]any);if !ok||len(x)!=len(y){return false}
        for i:=range x{if !localJSONValueEqual(x[i],y[i]){return false}}
        return true
    case map[string]any:
        y,ok:=b.(map[string]any);if !ok||len(x)!=len(y){return false}
        for k,v:=range x{w,ok:=y[k];if !ok||!localJSONValueEqual(v,w){return false}}
        return true
    case string:
        y,ok:=b.(string);return ok&&x==y
    case bool:
        y,ok:=b.(bool);return ok&&x==y
    case nil:return b==nil
    default:return false
    }
}

// Compare common binary PostgreSQL fields without allocating/encoding an
// intermediate value. Keep the existing pgx codec for more complex binary
// formats, and the exact JSONB structural comparator for raw evidence.
func localBEqualCell(types *pgtype.Map,oid uint32,val any,actual,scratch []byte)(bool,[]byte,error){
    if val==nil{return actual==nil,scratch,nil}
    if actual==nil{return false,scratch,nil}
    switch oid{
    case pgtype.TextOID,pgtype.VarcharOID,pgtype.BPCharOID:
        if s,ok:=val.(string);ok{return s==string(actual),scratch,nil}
    case pgtype.Int4OID:
        if n,ok:=val.(int32);ok{return len(actual)==4&&int32(binary.BigEndian.Uint32(actual))==n,scratch,nil}
    case pgtype.Int8OID:
        if n,ok:=val.(int64);ok{return len(actual)==8&&int64(binary.BigEndian.Uint64(actual))==n,scratch,nil}
    case pgtype.BoolOID:
        if b,ok:=val.(bool);ok{
            expected:=byte(0);if b{expected=1}
            return len(actual)==1&&actual[0]==expected,scratch,nil
        }
    case pgtype.UUIDOID:
        if u,ok:=val.(pgtype.UUID);ok&&u.Valid{return bytes.Equal(u.Bytes[:],actual),scratch,nil}
    case pgtype.NumericOID:
        if expected,ok:=val.(pgtype.Numeric);ok{
            var got pgtype.Numeric
            if err:=types.Scan(oid,pgtype.BinaryFormatCode,actual,&got);err!=nil{return false,scratch,err}
            // PostgreSQL normalizes numeric base-10000 digits. Compare exact
            // integer values, not an arbitrary equivalent binary encoding.
            if !expected.Valid||!got.Valid||expected.NaN||got.NaN||expected.InfinityModifier!=0||got.InfinityModifier!=0||expected.Int==nil||got.Int==nil{return false,scratch,nil}
            a,b:=new(big.Int).Set(expected.Int),new(big.Int).Set(got.Int)
            delta:=int64(expected.Exp)-int64(got.Exp)
            if delta>100||delta< -100{return false,scratch,errors.New("C1 local B: numeric exponent outside counter bounds")}
            if delta>0{a.Mul(a,new(big.Int).Exp(big.NewInt(10),big.NewInt(delta),nil))}
            if delta<0{b.Mul(b,new(big.Int).Exp(big.NewInt(10),big.NewInt(-delta),nil))}
            return a.Cmp(b)==0,scratch,nil
        }
    case pgtype.ByteaOID:
        if expected,ok:=val.([]byte);ok{return bytes.Equal(expected,actual),scratch,nil}
    case pgtype.ByteaArrayOID,pgtype.InetArrayOID,pgtype.Int4ArrayOID:
        equal,err:=candidateBArrayEqual(types,oid,val,actual)
        return equal,scratch,err
    case pgtype.TextArrayOID:
        if expected,ok:=val.([]string);ok{
            var got pgtype.Array[pgtype.Text]
            if err:=types.Scan(oid,pgtype.BinaryFormatCode,actual,&got);err!=nil{return false,scratch,err}
            if !got.Valid||len(got.Elements)!=len(expected){return false,scratch,nil}
            if len(got.Elements)==0{return len(got.Dims)==0||(len(got.Dims)==1&&got.Dims[0].Length==0&&got.Dims[0].LowerBound==1),scratch,nil}
            if len(got.Dims)!=1||got.Dims[0].LowerBound!=1||int(got.Dims[0].Length)!=len(expected){return false,scratch,nil}
            for i,x:=range got.Elements{if !x.Valid||x.String!=expected[i]{return false,scratch,nil}}
            return true,scratch,nil
        }
    case pgtype.JSONBOID:
        if raw,ok:=val.(json.RawMessage);ok{
            if len(actual)<1||actual[0]!=1{return false,scratch,errors.New("C1 local B: invalid JSONB binary version")}
            equal,err:=localJSONEqual(raw,actual[1:])
            return equal,scratch,err
        }
    }
    encoded,err:=types.Encode(oid,pgtype.BinaryFormatCode,val,scratch[:0])
    if err!=nil{return false,scratch,err}
    equal:=bytes.Equal(encoded,actual)
    if !equal&&oid==pgtype.JSONBOID{
        if len(encoded)<1||len(actual)<1||encoded[0]!=1||actual[0]!=1{return false,encoded[:0],errors.New("C1 local B: invalid JSONB binary version")}
        equal,err=localJSONEqual(encoded[1:],actual[1:])
    }
    return equal,encoded[:0],err
}

// Order by source ordinal rather than database insertion order. Child
// ordering reproduces the projector's parent, section and child ordinals.
func localBQuery(name string,mode ...bool)(string,error){
    relational:=len(mode)==1&&mode[0]
    table,ok:=sqlReadback[name]
    if relational {
        switch name{
        case "sensor_enrichment_name":table.join="JOIN pathfinder.sensor_observation o ON d.observation_at=o.observed_at AND d.observation_id=o.observation_id";ok=true
        case "sensor_health_interface","sensor_health_storage","sensor_health_lifecycle":table.join="JOIN pathfinder.sensor_health o ON d.health_id=o.health_id";ok=true
        }
    }
    if !ok{return "",errors.New("C1 local B: unsupported table")}
    cols:=localSchema(relational)[name]
    selectCols:=make([]string,len(cols))
    for i,c:=range cols{selectCols[i]="d."+c}
    where,order:="d.batch_id","d.record_ordinal"
    switch name{
    case "sensor_dns_question":where="o.batch_id";order="o.record_ordinal,d.question_ordinal"
    case "sensor_dns_record":where="o.batch_id";order="o.record_ordinal,CASE d.section WHEN 'answer' THEN 0 WHEN 'authority' THEN 1 WHEN 'additional' THEN 2 ELSE 3 END,d.record_ordinal"
    case "sensor_identity_endpoint":where="o.batch_id";order="o.record_ordinal,d.endpoint_ordinal"
    case "sensor_enrichment_name":where="o.batch_id";order="o.record_ordinal,d.name_side,d.name_ordinal"
    case "sensor_health_interface":where="o.batch_id";order="o.record_ordinal,d.interface_ordinal"
    case "sensor_health_storage":where="o.batch_id";order="o.record_ordinal,d.storage_kind"
    case "sensor_health_lifecycle":where="o.batch_id";order="o.record_ordinal,d.lifecycle_ordinal"
    }
    return "SELECT "+strings.Join(selectCols,",")+" FROM pathfinder."+name+" d "+table.join+
        " WHERE "+where+"=$1::text::uuid ORDER BY "+order,nil
}

// Check the exact binary column contract, row count and every expected cell.
func compareLocalTableRowsWithContract(conn *pgx.Conn,relational bool,rows pgx.Rows,table *sensorsor.Columns,name string,expectedCount int,oids []uint32,columns []string)error{
    if len(oids)==0||len(columns)!=len(oids){return errors.New("C1 local B: absent SQL comparison contract")}
    fields:=rows.FieldDescriptions()
    if len(fields)!=len(oids){
        // Query can return Rows before a server-side execution error is
        // surfaced. Do not disguise that error as a column contract drift.
        rows.Close()
        if err:=rows.Err();err!=nil{return fmt.Errorf("C1 local B: %s readback: %w",name,err)}
        return fmt.Errorf("C1 local B: %s SQL column count drift: got %d want %d",name,len(fields),len(oids))
    }
    for j,f:=range fields{
        if f.DataTypeOID!=oids[j]||f.Format!=pgtype.BinaryFormatCode||f.Name!=columns[j]{
            return errors.New("C1 local B: SQL field type or format drift")
        }
    }
    i:=0
    scratch:=make([]byte,0,4096)
    cache:=make(localValueCache)
    for rows.Next(){
        if i>=expectedCount{return fmt.Errorf("C1 local B: extra %s row",name)}
        actual:=rows.RawValues()
        var native []any
        var legacy []string
        width:=0
        if table.NativeRows!=nil{native=table.NativeRows[i];width=len(native)}else{legacy=table.Rows[i];width=len(legacy)}
        if width!=len(oids)||len(actual)!=len(oids){return errors.New("C1 local B: row width drift")}
        for j,oid:=range oids{
            var val any
            var err error
            if native!=nil{val,err=localNativeCopyValue(cache,oid,native[j],relational)}else{val,err=cache.value(oid,legacy[j])}
            if err!=nil{return err}
            if val==nil{
                if actual[j]!=nil{return fmt.Errorf("C1 local B: %s row %d unexpected nonnull %s",name,i+1,fields[j].Name)}
                continue
            }
            if actual[j]==nil{return fmt.Errorf("C1 local B: %s row %d unexpected null %s",name,i+1,fields[j].Name)}
            equal,nextScratch,err:=localBEqualCell(conn.TypeMap(),oid,val,actual[j],scratch)
            if err!=nil{return err}
            scratch=nextScratch
            if !equal{return fmt.Errorf("C1 local B: %s row %d mismatch %s",name,i+1,fields[j].Name)}
        }
        i++
    }
    if err:=rows.Err();err!=nil{return err}
    if i!=expectedCount{return fmt.Errorf("C1 local B: %s row count %d/%d",name,i,expectedCount)}
    return nil
}

