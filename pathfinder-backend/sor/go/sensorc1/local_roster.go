package sensorc1

import (
    "bytes"
    "crypto/sha256"
    "encoding/hex"
    "encoding/json"
    "errors"
    "io"
    "os"
    "path/filepath"
)

// Bounded metadata only; permits the larger sealed development roster.
const LocalRosterMaxBytes = 32 << 20
const localRosterMaxBytes = LocalRosterMaxBytes

// LoadLocalFrozenRoster verifies an independently exported, operator-pinned
// roster before decoding any source metadata. The native entry point must
// additionally require trusted file ownership and read-only source custody.
// No original capture bytes are read here.
func LoadLocalFrozenRoster(path,pin string)(LocalFrozenRoster,error){
    var r LocalFrozenRoster
    if !filepath.IsAbs(path)||filepath.Clean(path)!=path||!localDigest(pin){
        return r,errors.New("C1 local roster: absolute file and exact SHA-256 pin required")
    }
    before,err:=os.Lstat(path);if err!=nil{return r,err}
    if !before.Mode().IsRegular()||before.Size()<1||before.Size()>localRosterMaxBytes||
        before.Mode().Perm()&022!=0{return r,errors.New("C1 local roster: unsafe file mode or size")}
    f,err:=os.Open(path);if err!=nil{return r,err};defer f.Close()
    info,err:=f.Stat();if err!=nil{return r,err}
    if !os.SameFile(before,info){return r,errors.New("C1 local roster: file replaced")}
    raw,err:=io.ReadAll(io.LimitReader(f,localRosterMaxBytes+1));if err!=nil{return r,err}
    if len(raw)>localRosterMaxBytes||int64(len(raw))!=info.Size(){return r,errors.New("C1 local roster: length drift")}
    digest:=sha256.Sum256(raw)
    if hex.EncodeToString(digest[:])!=pin{return r,errors.New("C1 local roster: SHA-256 mismatch")}
    decoder:=json.NewDecoder(bytes.NewReader(raw));decoder.DisallowUnknownFields()
    if err=decoder.Decode(&r);err!=nil{return LocalFrozenRoster{},err}
    var extra any
    if err=decoder.Decode(&extra);err!=io.EOF{return LocalFrozenRoster{},errors.New("C1 local roster: trailing JSON")}
    after,err:=f.Stat();if err!=nil{return LocalFrozenRoster{},err}
    if after.Size()!=info.Size()||!after.ModTime().Equal(info.ModTime()){
        return LocalFrozenRoster{},errors.New("C1 local roster: changed during read")
    }
    return r,nil
}
