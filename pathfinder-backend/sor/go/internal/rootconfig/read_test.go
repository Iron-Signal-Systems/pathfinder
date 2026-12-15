package rootconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestReadRejectsUnsafeInput exercises refusals without requiring root or
// touching service files. TempDir is test-owned and removed automatically.
func TestReadRejectsUnsafeInput(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	valid := filepath.Join(dir, "config.json")
	if err := os.WriteFile(valid, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(valid, link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"config.json", dir + "/./config.json", link, dir, filepath.Join(dir, "missing.json")} {
		if _, err := Read(path); err == nil {
			t.Errorf("accepted unsafe path %q", path)
		}
	}
}

// TestReadFilePolicy tests the real UID/mode/size boundary, not a mocked
// owner. CI running as an unprivileged user proves owner refusal; root
// execution additionally proves valid reads and exact size/mode limits.
func TestReadFilePolicy(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.json")
	for _, tc := range []struct {
		name  string
		body  string
		mode  os.FileMode
		allow bool
	}{
		{"empty", "", 0600, false},
		{"valid", "{}", 0600, true},
		{"group writable", "{}", 0620, false},
		{"world writable", "{}", 0602, false},
		{"exact limit", strings.Repeat("x", MaxBytes), 0400, true},
		{"oversize", strings.Repeat("x", MaxBytes+1), 0600, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(tc.body), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(path, tc.mode); err != nil {
				t.Fatal(err)
			}
			raw, err := Read(path)
			want := tc.allow && os.Geteuid() == 0
			if (err == nil) != want || (want && string(raw) != tc.body) {
				t.Errorf("accepted=%t want=%t err=%v", err == nil, want, err)
			}
			if err := os.Chmod(path, 0600); err != nil {
				t.Fatal(err)
			}
		})
	}
}
