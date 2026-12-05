package main
import(
 "encoding/json"
 "flag"
 "fmt"
 "io"
 "os"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/observationv6"
)
func convertV6(args []string)error{
 flags:=flag.NewFlagSet("convert-v6",flag.ContinueOnError)
 flags.SetOutput(os.Stderr)
 verifyOnly:=flags.Bool("verify-only",false,"verify and count without emitting converted records")
 if err:=flags.Parse(args);err!=nil{return err}
 if flags.NArg()!=0{return fmt.Errorf("convert-v6 accepts V5 NDJSON on stdin only")}
 var output io.Writer=os.Stdout
 if *verifyOnly{output=io.Discard}
 stats,err:=observationv6.ConvertArchive(os.Stdin,output)
 if err!=nil{return fmt.Errorf("V6 conversion FAILED; discard partial output: %w",err)}
 if err=json.NewEncoder(os.Stderr).Encode(stats);err!=nil{return err}
 return nil
}
