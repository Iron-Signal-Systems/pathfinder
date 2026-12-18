package sensorc1

import(
 "bytes"
 "encoding/json"
 "errors"
 "io"
 "path/filepath"
 "strings"
 "time"
 ws "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/wirelesssor"
)
type retainedStageConfig struct{
 Side string `json:"side"`
 Role string `json:"role"`
 Ready string `json:"ready_dir"`
 State string `json:"state_dir"`
 Socket string `json:"socket"`
 BRoot string `json:"b_proof_dir"`
 CRoot string `json:"c_completion_dir"`
 Contract string `json:"contract_sha256"`
 Sensors []struct{Key string `json:"key"`;UUID string `json:"uuid"`} `json:"sensors"`
 Min *int `json:"min_workers"`
 Max *int `json:"max_workers"`
 Poll string `json:"poll"`
 Records *int `json:"projection_records"`
 Bytes *int `json:"projection_bytes"`
 Wireless *int `json:"wireless_records"`
 Reclaim *int `json:"reclaim_limit"`
 Timeout string `json:"reclaim_timeout"`
 // Explicit operator assertion, not a runtime choice.
 SlotMode bool `json:"slot_mode"`
}
// Strict, explicit stage configuration. Parsing performs no filesystem
// writes, connections or activation. expectedSide is fixed by rc script.
func ParseRetainedStageConfig(raw []byte,expectedSide,authorization string)(RetainedStageOptions,error){
 var zero RetainedStageOptions;var c retainedStageConfig
 if authorization!=CloneWriteAuthorization||len(raw)==0||len(raw)>16384{return zero,errors.New("explicit isolated stage authorization and bounded config required")}
 // Reject duplicate object keys at every depth, including sensor roster.
 probe:=json.NewDecoder(bytes.NewReader(raw))
 var value func(int)error
 value=func(depth int)error{
  if depth>8{return errors.New("retained config nesting limit")}
  tok,e:=probe.Token();if e!=nil{return e}
  switch tok{
  case json.Delim('{'):
   seen:=map[string]bool{}
   for probe.More(){k,e:=probe.Token();if e!=nil{return e};key,ok:=k.(string);if !ok||seen[key]{return errors.New("duplicate retained stage key")};seen[key]=true;if e=value(depth+1);e!=nil{return e}}
   tok,e=probe.Token();if e!=nil||tok!=json.Delim('}'){return errors.New("invalid retained config object")}
  case json.Delim('['):
   for probe.More(){if e=value(depth+1);e!=nil{return e}}
   tok,e=probe.Token();if e!=nil||tok!=json.Delim(']'){return errors.New("invalid retained config array")}
  }
  return nil
 }
 if e:=value(0);e!=nil{return zero,e}
 dec:=json.NewDecoder(bytes.NewReader(raw));dec.DisallowUnknownFields()
 if e:=dec.Decode(&c);e!=nil{return zero,e};if e:=dec.Decode(new(any));e!=io.EOF{return zero,errors.New("trailing retained config")}
 if c.Side!=expectedSide||c.Role==""||retainedRuntimeRoles[relationalStageRole(c.Side)]!=c.Role||!localDigest(c.Contract)||c.Min==nil||c.Max==nil||c.Records==nil||c.Bytes==nil||c.Wireless==nil||c.Reclaim==nil||len(c.Sensors)==0{return zero,errors.New("incomplete or mismatched retained stage config")}
 if !c.SlotMode{return zero,errors.New("retained stage config requires slot_mode=true")}
 roots:=[]string{c.Ready,c.State,c.BRoot,c.CRoot}
 for i,p:=range roots{
  if !filepath.IsAbs(p)||filepath.Clean(p)!=p||p=="/"{return zero,errors.New("canonical retained root required")}
  for _,q:=range roots[:i]{if p==q||strings.HasPrefix(p,q+"/")||strings.HasPrefix(q,p+"/"){return zero,errors.New("retained roots must be separate")}}
 }
 if !localSocketPath.MatchString(c.Socket)||filepath.Clean(c.Socket)!=c.Socket{return zero,errors.New("local socket required")}
 poll,e:=time.ParseDuration(c.Poll);if e!=nil{return zero,e};timeout,e:=time.ParseDuration(c.Timeout);if e!=nil{return zero,e}
 l:=LiveOptions{Side:c.Side,Role:c.Role,Directory:c.Ready,StateDir:c.State,Socket:c.Socket,Authorization:authorization,MinWorkers:*c.Min,MaxWorkers:*c.Max,PollInterval:poll}
 for _,s:=range c.Sensors{l.Sensors=append(l.Sensors,LiveSensor{SensorID:s.Key,SensorUUID:s.UUID})}
 if _,_,ok:=liveWorkerBounds(l);!ok||!l.validRoster()||poll<time.Second||poll>time.Minute||timeout<=0||timeout>5*time.Minute||*c.Records<1||*c.Records>liveProjectionRecords||*c.Bytes<1||*c.Bytes>liveProjectionSourceBytes||*c.Wireless<1||*c.Wireless>ws.MaxRecords||*c.Reclaim<1||*c.Reclaim>10000{return zero,errors.New("invalid retained stage bounds")}
 return RetainedStageOptions{Live:l,BRoot:c.BRoot,CRoot:c.CRoot,Contract:c.Contract,MaxRecords:*c.Records,MaxBytes:*c.Bytes,WirelessRecords:*c.Wireless,ReclaimLimit:*c.Reclaim,ReclaimTimeout:timeout},nil
}
