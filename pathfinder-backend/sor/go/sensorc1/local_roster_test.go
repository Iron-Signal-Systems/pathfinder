package sensorc1

import (
    "encoding/json"
    "os"
    "path/filepath"
    "reflect"
    "testing"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
)

func TestLoadLocalFrozenRosterPinAndFormat(t *testing.T){
    _,r:=localRosterFixture(t,sensoringest.Observations,true)
    raw,err:=json.Marshal(r);if err!=nil{t.Fatal(err)}
    dir:=t.TempDir()
    path:=filepath.Join(dir,"accepted.json")
    write:=func(b []byte,mode os.FileMode){
        t.Helper()
        if err:=os.WriteFile(path,b,0600);err!=nil{t.Fatal(err)}
        if err:=os.Chmod(path,mode);err!=nil{t.Fatal(err)}
    }
    write(raw,0600)
    got,err:=LoadLocalFrozenRoster(path,localTestDigest(raw))
    if err!=nil||!reflect.DeepEqual(got,r){t.Fatalf("valid pinned roster: %+v %v",got,err)}
    if _,err=LoadLocalFrozenRoster(path,localTestDigest([]byte("wrong")));err==nil{t.Fatal("wrong pin accepted")}
    if err=os.Symlink(path,filepath.Join(dir,"link"));err!=nil{t.Fatal(err)}
    if _,err=LoadLocalFrozenRoster(filepath.Join(dir,"link"),localTestDigest(raw));err==nil{t.Fatal("symlink accepted")}
    write(raw,0666)
    if _,err=LoadLocalFrozenRoster(path,localTestDigest(raw));err==nil{t.Fatal("writable roster accepted")}
    for _,bad:=range [][]byte{append(append([]byte{},raw...),[]byte(" {}")...),[]byte("{\"unknown\":true}")}{
        write(bad,0600)
        if _,err=LoadLocalFrozenRoster(path,localTestDigest(bad));err==nil{t.Fatal("invalid pinned roster format accepted")}
    }
}
