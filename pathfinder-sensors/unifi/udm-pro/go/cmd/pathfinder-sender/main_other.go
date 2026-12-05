//go:build !linux && !freebsd && !darwin

package main
import("fmt";"os")
func main(){fmt.Fprintln(os.Stderr,"PATHFINDER_SENDER_FAILED: unsupported operating system");os.Exit(1)}
