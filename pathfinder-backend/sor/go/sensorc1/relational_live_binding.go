package sensorc1

import(
 "encoding/json"
 "errors"
 "os"
)

// Exact original binding layout. The only mutable fields are bounded
// projection window sizes, which do not affect evidence or checkpoint
// identity. Never rewrite the original binding or adopt another epoch.
type retainedLiveBinding struct{
 Epoch,Side,DB,OID,Role,Socket string
 Options relationalDispatchOptions
 Roster []LiveSensor
}

func checkRetainedLiveBinding(path string,want retainedLiveBinding)error{
 canonical,e:=json.Marshal(want);if e!=nil{return e}
 i,e:=os.Lstat(path)
 if errors.Is(e,os.ErrNotExist){return livePublish(path,canonical)}
 if e!=nil{return e}
 if !i.Mode().IsRegular()||i.Mode().Perm()!=0600||i.Size()<1||i.Size()>128<<10{return errors.New("invalid retained state binding")}
 raw,e:=os.ReadFile(path);if e!=nil{return e}
 var previous retainedLiveBinding
 if e=json.Unmarshal(raw,&previous);e!=nil{return e}
 if previous.Options.MaxRecords<1||previous.Options.MaxRecords>retainedProjectionMaxRecords||previous.Options.MaxBytes<1||previous.Options.MaxBytes>retainedProjectionMaxBytes{return errors.New("invalid retained projection binding")}
 want.Options.MaxRecords=previous.Options.MaxRecords
 want.Options.MaxBytes=previous.Options.MaxBytes
 expected,e:=json.Marshal(want);if e!=nil{return e}
 if string(expected)!=string(raw){return errors.New("retained state binding conflicts with custody identity")}
 return nil
}
