// Command sensor-retained-maintenance starts the independent retained storage
// maintenance owner. It is not a receiver, evidence writer, or A-slot reclaimer.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/retention"
)

// configBytes reads the root-controlled maintenance configuration, bounded to
// 16 KiB. Check the opened file's metadata and read one extra byte to detect
// growth after stat. Deployment must protect ancestor directories; the
// pathname symlink check is not an atomic no-follow open. This helper never
// changes the file or activates maintenance.
// References: https://pkg.go.dev/path/filepath#EvalSymlinks
// https://pkg.go.dev/os#File.Stat and https://pkg.go.dev/io#LimitReader
func configBytes(path string) ([]byte, error) {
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
	if !ok || stat.Uid != 0 || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 || info.Size() < 1 || info.Size() > 16384 {
		return nil, errors.New("root-controlled regular configuration required")
	}
	raw, err := io.ReadAll(io.LimitReader(file, 16385))
	if err != nil {
		return nil, err
	}
	if len(raw) > 16384 {
		return nil, errors.New("oversize maintenance config")
	}
	return raw, nil
}

// run validates explicit operator intent and typed policy before opening a
// dedicated PostgreSQL connection. OpenRetainedMaintenance verifies the
// actual session role, database, socket and tablespace privileges; the
// authorization string is a safety interlock, not a credential.
// The schedule owns all durable maintenance operations and their error policy.
func run() error {
	configPath := flag.String("config", "", "absolute root-controlled retained maintenance JSON")
	authorization := flag.String("authorization", "", "explicit isolated retained clone authorization")
	flag.Parse()
	if flag.NArg() != 0 || *authorization != retention.RetainedMaintenanceAuthorization {
		return errors.New("explicit retained authorization required")
	}

	raw, err := configBytes(*configPath)
	if err != nil {
		return err
	}
	socket, options, err := retention.ParseRetainedRuntime(raw)
	if err != nil {
		return err
	}

	// SIGTERM and interrupt cancel the schedule. Close the connection even
	// after the service context has been canceled.
	// https://pkg.go.dev/os/signal#NotifyContext
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	conn, err := retention.OpenRetainedMaintenance(ctx, socket, *authorization, options)
	if err != nil {
		return err
	}
	defer conn.Close(context.Background())

	return retention.RunRetainedSchedule(ctx, conn, options, func(progress retention.RetainedScheduleProgress) {
		// Progress is a fixed struct of string/integer fields, not a durable
		// transaction receipt. Preserve the existing log format.
		rawProgress, _ := json.Marshal(progress)
		fmt.Printf("PATHFINDER_RETAINED_MAINTENANCE %s\n", rawProgress)
	})
}

// main reports an unsuccessful startup or schedule failure to the service
// supervisor rather than swallowing the error.
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
