// Package rootconfig reads trusted local service configuration. It does not
// parse policy, open database connections, or authorize service activation.
package rootconfig

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

// MaxBytes is the maximum accepted configuration file length in bytes.
const MaxBytes = 16 * 1024

// Read reads a root-owned regular file at an absolute canonical path.
// Group/world write permission and symlink paths are refused. Inspect the
// opened descriptor and read one extra byte to detect growth after stat.
// Deployment must protect parent directories: EvalSymlinks and Open are
// separate operations, not an atomic no-follow open.
// References: https://pkg.go.dev/path/filepath#EvalSymlinks
// https://pkg.go.dev/os#File.Stat and https://pkg.go.dev/io#LimitReader
func Read(path string) ([]byte, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, errors.New("absolute canonical config path required")
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != path {
		return nil, errors.New("config path must not contain symlinks")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != 0 || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 || info.Size() < 1 || info.Size() > MaxBytes {
		return nil, errors.New("root-controlled regular configuration required")
	}
	raw, err := io.ReadAll(io.LimitReader(file, MaxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > MaxBytes {
		return nil, errors.New("oversize maintenance config")
	}
	return raw, nil
}
