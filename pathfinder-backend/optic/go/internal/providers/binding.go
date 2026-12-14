package providers

import (
 "errors"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/source"
)

// ValidateBinding checks exact compiled candidate identity, endpoint, approved
// parser profile and conservative minimum cadence. It does not establish
// legal approval, verify a live endpoint, or authorize deployment.
func ValidateBinding(c source.Collection,profile string)error{
 all:=append(DropCandidates(),KEVCandidate())
 for _,v:=range all{
  if c.Provider!=v.Provider||c.Key!=v.Collection{continue}
  if c.Adapter!=v.Adapter.Key||c.Endpoint!=v.Adapter.Endpoint||profile!=v.Profile||c.CredentialRef!=""||c.ScheduleSeconds<v.MinIntervalSeconds||c.RetrySeconds<v.MinIntervalSeconds{return errors.New("provider contract binding or cadence mismatch")}
  return source.Validate([]source.Collection{c},[]source.Adapter{v.Adapter})
 }
 return errors.New("unknown provider collection")
}

func Candidates()[]Candidate{return append(DropCandidates(),KEVCandidate())}
func Adapters()[]source.Adapter{
 var out []source.Adapter
 for _,c:=range Candidates(){out=append(out,c.Adapter)}
 return out
}
// EnabledProfiles admits only exact, explicitly configured candidates.
// No provider becomes enabled merely because its parser is compiled.
func EnabledProfiles(collections []source.Collection)([]string,error){
 out:=[]string{}
 for _,c:=range collections{
  if !c.Enabled{continue}
  matched:=false
  for _,v:=range Candidates(){
   if c.Provider!=v.Provider||c.Key!=v.Collection{continue}
   if e:=ValidateBinding(c,v.Profile);e!=nil{return nil,e}
   out=append(out,v.Profile);matched=true;break
  }
  if !matched{return nil,errors.New("unknown enabled provider")}
 }
 return out,nil
}
