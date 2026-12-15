// Package managedprofile defines the shared producer/sender lane contract.
package managedprofile

import (
	"fmt"
	"os"
	"path/filepath"
)

// Streams returns the canonical iteration order, independent of map ordering.
func Streams() []string {
	return []string{"observations", "conntrack", "identity", "health"}
}

func Enabled[T any](lanes map[string]T) []string {
	out := make([]string, 0, len(lanes))
	for _, name := range Streams() {
		if _, ok := lanes[name]; ok {
			out = append(out, name)
		}
	}
	return out
}

// Observations and health are required for every managed network sensor.
// Conntrack and lease-derived identity are optional source capabilities.
func Validate[T any](lanes map[string]T) error {
	for _, name := range []string{"observations", "health"} {
		if _, ok := lanes[name]; !ok {
			return fmt.Errorf("required managed lane missing: %s", name)
		}
	}
	if len(Enabled(lanes)) != len(lanes) {
		return fmt.Errorf("unknown managed lane")
	}
	return nil
}

// CheckCustody refuses to omit any existing active/release lane, even if
// currently empty. Capability changes are fresh-install only; there is no
// automatic deletion, retirement, or orphaning of earlier lane custody.
func CheckCustody[T any](root string, lanes map[string]T) error {
 if err:=Validate(lanes);err!=nil{return err}
 return checkCustody(root,lanes)
}

// Candidate radio lanes are local-only; the sender continues to use
// Validate and CheckCustody, which refuse these unadmitted streams.
func EnabledCandidate[T any](lanes map[string]T)[]string{
 out:=Enabled(lanes)
 for _,name:=range []string{"wifi","bluetooth_classic","bluetooth_le"}{if _,ok:=lanes[name];ok{out=append(out,name)}}
 return out
}
func ValidateCandidate[T any](lanes map[string]T)error{
 for _,name:=range []string{"observations","health"}{if _,ok:=lanes[name];!ok{return fmt.Errorf("required managed lane missing: %s",name)}}
 if len(EnabledCandidate(lanes))!=len(lanes){return fmt.Errorf("unknown candidate lane")}
 return nil
}
func CheckCandidateCustody[T any](root string,lanes map[string]T)error{
 if err:=ValidateCandidate(lanes);err!=nil{return err}
 return checkCustody(root,lanes)
}
func checkCustody[T any](root string,lanes map[string]T)error{
	for _, kind := range []string{"active", "release"} {
		dir := filepath.Join(root, kind)
		entries, err := os.ReadDir(dir)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if _, ok := lanes[entry.Name()]; !ok || !entry.IsDir() {
				return fmt.Errorf("unconfigured or unsafe managed custody lane %s/%s; preserve existing custody and use a fresh root", kind, entry.Name())
			}
		}
	}
	return nil
}
