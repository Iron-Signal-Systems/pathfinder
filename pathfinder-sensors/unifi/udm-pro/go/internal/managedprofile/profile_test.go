package managedprofile

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLaneCapabilities(t *testing.T) {
	lanes := map[string]int{"health": 1, "observations": 1}
	if err := Validate(lanes); err != nil {
		t.Fatal(err)
	}
	if got := Enabled(lanes); !reflect.DeepEqual(got, []string{"observations", "health"}) {
		t.Fatal(got)
	}
	lanes["conntrack"] = 1
	lanes["identity"] = 1
	if err := Validate(lanes); err != nil {
		t.Fatal(err)
	}
	lanes["unsupported"] = 1
	if Validate(lanes) == nil {
		t.Fatal("unknown lane accepted")
	}
	delete(lanes, "unsupported")
	delete(lanes, "health")
	if Validate(lanes) == nil {
		t.Fatal("required health lane omitted")
	}
}

func TestExistingOmittedCustodyFailsClosed(t *testing.T) {
	root := t.TempDir()
	lanes := map[string]int{"health": 1, "observations": 1}
	if err := CheckCustody(root, lanes); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"active", "release"} {
		dir := filepath.Join(root, kind, "conntrack")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if CheckCustody(root, lanes) == nil {
			t.Fatalf("omitted %s custody accepted", kind)
		}
		if err := os.Remove(dir); err != nil {
			t.Fatal(err)
		}
	}
}
