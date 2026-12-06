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

// MetadataSession chooses only known provider contracts. The dispatcher
// persists the metadata atomically with the complete stream seal.
func MetadataSession(profile string)func()(processing.Parser,func()(processing.ProviderMetadata,error),error){
 return func()(processing.Parser,func()(processing.ProviderMetadata,error),error){
  if profile==KEVProfile{
   p:=NewKEVParser()
   return p.Parse,func()(processing.ProviderMetadata,error){
    if e:=p.Finish();e!=nil{return processing.ProviderMetadata{},e}
    m,_:=p.Metadata();return processing.ProviderMetadata{Count:m.Records,CoverageDate:m.LatestDateAdded},nil
   },nil
  }
  p,e:=NewDropParser(profile);if e!=nil{return nil,nil,e}
  return p.Parse,func()(processing.ProviderMetadata,error){
   if e:=p.Finish();e!=nil{return processing.ProviderMetadata{},e}
   m,_:=p.Metadata();t:=m.GeneratedAt();return processing.ProviderMetadata{Count:m.Records,ReleasedAt:&t},nil
  },nil
 }
}
