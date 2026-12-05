package sensorc1

import (
    "context"
    "os"
    "path/filepath"
    "reflect"
    "testing"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
)

func TestDevelopmentRosterMatchesHistoricalSourceIdentities(t *testing.T){
    for _,stream:=range []sensoringest.Stream{sensoringest.Observations,sensoringest.Conntrack,sensoringest.Identity,sensoringest.Health}{
        t.Run(string(stream),func(t *testing.T){
            root,want:=localRosterFixture(t,stream,true)
            got,err:=BuildDevelopmentFrozenRoster(context.Background(),root,sensorID,sensorUUID,2,nil)
            if err!=nil||!reflect.DeepEqual(got,want){t.Fatalf("roster mismatch: got=%+v want=%+v err=%v",got,want,err)}
            path:=filepath.Join(root,want.Segments[0].RelativePath)
            raw,err:=os.ReadFile(path);if err!=nil{t.Fatal(err)}
            if err=os.WriteFile(path,raw[:len(raw)-3],0600);err!=nil{t.Fatal(err)}
            if _,err=BuildDevelopmentFrozenRoster(context.Background(),root,sensorID,sensorUUID,2,nil);err==nil{t.Fatal("truncated gzip accepted")}
        })
    }
}
func TestDevelopmentRosterRejectsActive(t *testing.T){
    root,_:=localRosterFixture(t,sensoringest.Observations,false)
    if _,err:=BuildDevelopmentFrozenRoster(context.Background(),root,sensorID,sensorUUID,1,nil);err==nil{t.Fatal("active evidence accepted")}
}
