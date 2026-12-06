package providers

import "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/processing"

// DropSession supplies dispatcher-compatible per-artifact state. The
// dispatcher must verify the original bytes and invoke Finish before Seal.
func DropSession(profile string)func()(processing.Parser,func()error,error){
 return func()(processing.Parser,func()error,error){
  p,e:=NewDropParser(profile);if e!=nil{return nil,nil,e}
  return p.Parse,p.Finish,nil
 }
}
