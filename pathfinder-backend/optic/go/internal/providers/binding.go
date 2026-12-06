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
