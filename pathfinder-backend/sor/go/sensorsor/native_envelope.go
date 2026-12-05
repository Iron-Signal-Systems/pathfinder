package sensorsor

// Native envelope validation reuses the typed projection decode. Inspect
// only top-level field names and value kinds; do not allocate a RawMessage
// map or decode the same timestamp/header a second time. The typed decode
// MUST have succeeded before this function is called. Ambiguous JSON keys
// fall back to the original exact-name/last-value validation contract.
import (
    "bytes"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
)

type envelopeField struct{ name string; kind byte }
var envelopeCommon=[]envelopeField{{"schema_version",'"'},{"observed_at",'"'}}
var envelopeObservation=[]envelopeField{{"sensor_id",'"'},{"observed",'{'},{"context",'{'},{"enrichment",'{'}}
var envelopeConntrack=[]envelopeField{{"record_type",'"'},{"event_type",'"'},{"original",'{'},{"reply",'{'},{"original_counters",'{'},{"reply_counters",'{'}}
var envelopeIdentity=[]envelopeField{{"record_type",'"'},{"endpoints",'['}}
var envelopeHealth=[]envelopeField{{"record_type",'"'},{"capture",'{'},{"conntrack",'{'},{"identity",'{'},{"storage",'{'}}

func envelopeSpace(b byte)bool{return b==' '||b=='\n'||b=='\r'||b=='\t'}

// Called only on syntactically valid JSON. Skip strings without decoding
// their contents. Return the index after the closing quote.
func envelopeStringEnd(raw []byte,i int)int{
    for i++;i<len(raw);i++{
        if raw[i]=='\\'{i++;continue}
        if raw[i]=='"'{return i+1}
    }
    return len(raw)
}

// Skip one valid JSON value without allocating nested objects.
func envelopeValueEnd(raw []byte,i int)int{
    if raw[i]=='"'{return envelopeStringEnd(raw,i)}
    if raw[i]=='{'||raw[i]=='['{
        depth:=0
        for i<len(raw){
            switch raw[i]{
            case '"':i=envelopeStringEnd(raw,i);continue
            case '{','[':depth++
            case '}',']':depth--;if depth==0{return i+1}
            }
            i++
        }
        return i
    }
    for i<len(raw)&&raw[i]!=','&&raw[i]!='}'&&!envelopeSpace(raw[i]){i++}
    return i
}

func validateNativeEnvelope(stream string,raw []byte,expectedSensor string,header projectionHeader,sensor,event string)error{
    fallback:=func()error{_,err:=sensoringest.Validate(sensoringest.Stream(stream),raw,expectedSensor);return err}
    if len(raw)==0||len(raw)>sensoringest.MaxRecordBytes{return fallback()}
    raw=bytes.TrimSpace(raw)
    if len(raw)<2||raw[0]!='{'{return fallback()}
    var fields []envelopeField
    version,kind:="",""
    switch stream{
    case "observations":fields=envelopeObservation;version="5"
    case "conntrack":fields=envelopeConntrack;version="1";kind="conntrack_event"
    case "identity":fields=envelopeIdentity;version="1";kind="endpoint_identity_snapshot"
    case "health":fields=envelopeHealth;version="2";kind="sensor_health"
    default:return fallback()
    }
    var seen uint32
    for i:=1;i<len(raw);{
        for i<len(raw)&&(envelopeSpace(raw[i])||raw[i]==','){i++}
        if i==len(raw)||raw[i]=='}'{break}
        if raw[i]!='"'{return fallback()}
        end:=envelopeStringEnd(raw,i)
        if end<=i+1||end>len(raw){return fallback()}
        key:=raw[i+1:end-1]
        // encoding/json's typed field matching is case insensitive and
        // recognizes escaped keys. Keep the historical exact-name check
        // for any such record instead of making assumptions.
        for _,ch:=range key{if ch=='\\'||ch>127||(ch>='A'&&ch<='Z'){return fallback()}}
        i=end
        for i<len(raw)&&envelopeSpace(raw[i]){i++}
        if i==len(raw)||raw[i]!=':'{return fallback()}
        i++
        for i<len(raw)&&envelopeSpace(raw[i]){i++}
        if i==len(raw){return fallback()}
        match:=-1
        var want byte
        for j,f:=range envelopeCommon{if string(key)==f.name{match=j;want=f.kind;break}}
        if match<0{for j,f:=range fields{if string(key)==f.name{match=j+len(envelopeCommon);want=f.kind;break}}}
        if match>=0{
            bit:=uint32(1)<<match
            // Duplicate required keys may merge in typed decoding but
            // overwrite in the original map. Preserve old validation.
            if seen&bit!=0||raw[i]!=want{return fallback()}
            seen|=bit
        }
        i=envelopeValueEnd(raw,i)
    }
    if seen!=(uint32(1)<<(len(envelopeCommon)+len(fields)))-1{return fallback()}
    if header.SchemaVersion!=version||header.ObservedAt==""||(kind!=""&&header.RecordType!=kind){return fallback()}
    if stream=="observations"&&(sensor==""||sensor=="not_known"||sensor=="no_record"||(expectedSensor!=""&&sensor!=expectedSensor)){return fallback()}
    if stream=="conntrack"&&event!="new"&&event!="update"&&event!="destroy"{return fallback()}
    // commonFields parses and validates observed_at exactly once.
    return nil
}
