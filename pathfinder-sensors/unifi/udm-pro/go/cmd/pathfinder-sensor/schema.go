package main
import "fmt"

// Never mix V6 with existing V5 rolling storage or live delivery. Native
// experimental stdout is a diagnostic stream until the custody and receiver
// version gates are integrated. Existing V5 operation remains unchanged.
func validateObservationOutput(schema,outputDir string)error{
 switch schema{
 case "5":return nil
 case "6":
  if outputDir!=""{return fmt.Errorf("experimental V6 requires stdout; existing rolling storage is V5-only")}
  return nil
 case "7":
  if outputDir!=""{return fmt.Errorf("candidate V7 requires stdout; managed V6 custody remains closed")}
  return nil
 default:return fmt.Errorf("unsupported --observation-schema %q",schema)
 }
}
