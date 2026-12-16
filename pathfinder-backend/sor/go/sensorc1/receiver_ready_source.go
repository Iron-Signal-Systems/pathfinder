package sensorc1

import (
    "bytes"
    "encoding/hex"
    "io"
    "os"
    "path/filepath"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
)

// receiverBatchReference binds an original's receiver key to its stable
// custody reference. It is not a verification or reclamation decision.
func receiverBatchReference(key string)string{return "receiver-ready:"+key}

// Consume only complete, bounded hint lines from the receiver-owned
// append-only advisory file. Missing or malformed hints never suppress
// durable reconciliation. No payload bytes are read here.
func receiverHintKeys(dir string,offset int64)(keys []string,next int64,available bool){
    path:=filepath.Join(dir,sensoringest.ReadyHintFilename)
    info,err:=os.Lstat(path)
    if err!=nil||!info.Mode().IsRegular()||info.Mode().Perm()!=0640{return nil,0,false}
    if offset<0||offset>info.Size(){offset=0}
    if offset==info.Size(){return nil,offset,true}
    f,err:=os.Open(path);if err!=nil{return nil,0,false}
    defer f.Close()
    opened,err:=f.Stat();if err!=nil||!os.SameFile(info,opened){return nil,0,false}
    if _,err=f.Seek(offset,io.SeekStart);err!=nil{return nil,0,false}
    raw,err:=io.ReadAll(io.LimitReader(f,128<<10));if err!=nil{return nil,offset,false}
    end:=bytes.LastIndexByte(raw,'\n')
    if end<0{
        if len(raw)==128<<10{return nil,offset+int64(len(raw)),false}
        return nil,offset,true
    }
    for _,line:=range bytes.Split(raw[:end],[]byte{'\n'}){
        if len(line)!=64{continue}
        var decoded [32]byte
        if _,err=hex.Decode(decoded[:],line);err==nil&&hex.EncodeToString(decoded[:])==string(line){keys=append(keys,string(line))}
    }
    return keys,offset+int64(end+1),true
}
