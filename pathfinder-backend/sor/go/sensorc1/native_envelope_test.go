package sensorc1

import (
    "bytes"
    "encoding/json"
    "testing"
    "reflect"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

func TestNativeEnvelopePreservesValidationAndProjection(t *testing.T){
    for _,stream:=range []sensoringest.Stream{sensoringest.Observations,sensoringest.Conntrack,sensoringest.Identity,sensoringest.Health}{
        t.Run(string(stream),func(t *testing.T){
            o:=originalFor(stream)
            raw:=bytes.TrimSpace(o.Input.Payload)
            var fields map[string]json.RawMessage
            if err:=json.Unmarshal(raw,&fields);err!=nil{t.Fatal(err)}
            variants:=[][]byte{raw,append([]byte(" \t"),raw...)}
            for _,key:=range []string{"schema_version","observed_at","sensor_id","record_type","event_type","observed","context","enrichment","original","reply","original_counters","reply_counters","endpoints","capture","conntrack","identity","storage"}{
                old,exists:=fields[key];if !exists{continue}
                for _,value:=range []json.RawMessage{nil,json.RawMessage("null"),json.RawMessage("[]"),json.RawMessage("{}"),json.RawMessage(`"wrong"`),json.RawMessage("123")}{
                    if value==nil{delete(fields,key)}else{fields[key]=value}
                    b,err:=json.Marshal(fields);if err!=nil{t.Fatal(err)}
                    variants=append(variants,b)
                }
                fields[key]=old
                // Duplicate exact keys, escaped names and case variants must
                // preserve the previous validator/projector behavior.
                suffix:=append([]byte(`,"`+key+`":null}`),[]byte{}...)
                variants=append(variants,append(append([]byte(nil),raw[:len(raw)-1]...),suffix...))
            }
            variants=append(variants,bytes.Replace(raw,[]byte(`"schema_version"`),[]byte(`"Schema_version"`),1))
            variants=append(variants,bytes.Replace(raw,[]byte(`"schema_version"`),[]byte(`"schema_\u0076ersion"`),1))
            for i,v:=range variants{
                in:=o.Input;in.Payload=append(append([]byte(nil),v...),'\n')
                legacy,le:=Prepare(in)
                native,ne:=prepare(in,true)
                if (le==nil)!=(ne==nil){t.Fatalf("variant %d legacy=%v native=%v raw=%s",i,le,ne,v)}
                if le!=nil{continue}
                expected:=sensorsor.NewNative()
                if err:=expected.Append(string(stream),sensorsor.Context{SensorUUID:in.SensorUUID,BatchUUID:in.BatchUUID,StartOrdinal:1},in.SegmentOrdinalStart,v);err!=nil{t.Fatal(err)}
                if legacy.PayloadSHA256!=native.PayloadSHA256||!reflect.DeepEqual(expected,native.Evidence){t.Fatalf("variant %d changed evidence projection",i)}
            }
        })
    }
}
