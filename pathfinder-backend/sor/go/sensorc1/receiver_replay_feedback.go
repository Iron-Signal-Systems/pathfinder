package sensorc1

import (
    "io"
    "os"
    "strconv"
    "strings"
    "time"
)

// This is a scheduling hint, not a custody or commit proof. Stale,
// missing, corrupt or mismatched samples revert to CPU-only admission.
// The launcher publishes via atomic rename outside the custody tree.
func parseReplayBacklog(raw string, now time.Time, total int64)(int64,bool){
    f:=strings.Fields(raw)
    if len(f)!=3{return 0,false}
    stamp,e1:=strconv.ParseInt(f[0],10,64)
    ready,e2:=strconv.ParseInt(f[1],10,64)
    committed,e3:=strconv.ParseInt(f[2],10,64)
    if e1!=nil||e2!=nil||e3!=nil||stamp<=0||stamp>now.Unix()+1||stamp<now.Unix()-5||
        ready<0||ready>total||committed<0||committed>total{return 0,false}
    // Independently sampled counters may momentarily cross.
    return max(int64(0),ready-committed),true
}
func readReplayBacklog(path string, now time.Time,total int64)(int64,bool){
    info,err:=os.Lstat(path)
    if err!=nil||!info.Mode().IsRegular()||info.Mode().Perm()!=0444||info.Size()>128{return 0,false}
    f,err:=os.Open(path);if err!=nil{return 0,false}
    defer f.Close()
    opened,err:=f.Stat()
    if err!=nil||!os.SameFile(info,opened){return 0,false}
    raw,err:=io.ReadAll(io.LimitReader(f,129))
    if err!=nil||len(raw)>128{return 0,false}
    return parseReplayBacklog(string(raw),now,total)
}
