//go:build linux

package main

import(
 "encoding/json"
 "fmt"
 "os"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/interfaces"
)

func run()error{
 if len(os.Args)!=1{return fmt.Errorf("interface probe takes no arguments")}
 links,err:=interfaces.DiscoverCaptureLinks();if err!=nil{return err}
 decisions,err:=interfaces.PlanEthernetCapture(links);if err!=nil{return err}
 return json.NewEncoder(os.Stdout).Encode(decisions)
}
func main(){if err:=run();err!=nil{fmt.Fprintln(os.Stderr,err);os.Exit(1)}}
