// Command sensor-retained-stage starts one retained evidence processing role.
// The FreeBSD rc scripts select A, B, C or reclamation; the command does not
// start the receiver or maintenance service, install SQL, or change privileges.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorc1"
)

// configBytes reads a bounded configuration from an absolute, canonical path.
// The file must be root-owned, regular, and not group/world writable. Reject
// symlink resolution changes before opening it; inspect the opened descriptor
// rather than trusting only a pathname stat. Deployment must separately protect
// parent directories: the pre-open symlink check is not an atomic no-follow open.
// Reading performs no activation or mutation. The extra byte detects growth
// beyond the 16 KiB limit between stat and read.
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

// main collects explicit startup options, validates configuration, and hands
// control to the role-specific runtime. The runtime owns database connections,
// worker scheduling and proof-gated writes; this command only supplies options
// and reports progress. Exit 2 indicates rejected startup input; exit 1
// indicates a runtime error. No success is reported for either failure.
func main() {
	var options sensorc1.RetainedStageOptions
	configPath := flag.String("config", "", "absolute root-controlled stage JSON; exclusive with operational flags")
	// live points into options, including after the typed config assignment.
	live := &options.Live
	live.Relational = true
	live.V7Admission = true
	live.WirelessAdmission = true

	flag.StringVar(&live.Side, "side", "", "a, b, c or reclaim")
	flag.StringVar(&live.Directory, "ready-dir", "", "receiver-owned READY directory")
	flag.StringVar(&live.StateDir, "state-dir", "", "private stage state directory")
	flag.StringVar(&live.Socket, "socket", "", "local PostgreSQL Unix socket directory")
	flag.StringVar(&live.Role, "role", "", "dedicated pf_retained_* role")
	flag.StringVar(&live.Authorization, "authorization", "", "isolated clone authorization")
	flag.StringVar(&options.BRoot, "b-proof-dir", "", "independent B proof directory")
	flag.StringVar(&options.CRoot, "c-completion-dir", "", "independent C completion directory")
	flag.StringVar(&options.Contract, "contract-sha256", "", "pinned retained contract")
	flag.IntVar(&live.MinWorkers, "min-workers", 1, "minimum workers")
	flag.IntVar(&live.MaxWorkers, "max-workers", 4, "maximum workers")
	flag.DurationVar(&live.PollInterval, "poll", 5*time.Second, "poll interval")
	flag.IntVar(&options.MaxRecords, "projection-records", 4096, "wired projection records per window")
	flag.IntVar(&options.MaxBytes, "projection-bytes", 8<<20, "wired projection source bytes per window")
	flag.IntVar(&options.WirelessRecords, "wireless-records", 1024, "wireless records per window")
	flag.IntVar(&options.ReclaimLimit, "reclaim-limit", 128, "pending originals examined per pass")
	flag.DurationVar(&options.ReclaimTimeout, "reclaim-timeout", 45*time.Second, "reclaim pass timeout")
	flag.Func("sensor", "registered key=UUID (repeat)", func(value string) error {
		// Collect explicit sensor key/UUID pairs. The runtime verifies the
		// registered roster; this syntax check alone is not authentication.
		key, id, ok := strings.Cut(value, "=")
		if !ok || key == "" || id == "" {
			return fmt.Errorf("sensor must be key=UUID")
		}
		live.Sensors = append(live.Sensors, sensorc1.LiveSensor{SensorID: key, SensorUUID: id})
		return nil
	})
	flag.Parse()

	if *configPath != "" {
		// Visit reports flags explicitly supplied by the caller, not defaults.
		// Only the rc-selected role and authorization may accompany the file;
		// reject partial overrides rather than merge two sources of authority.
		// https://pkg.go.dev/flag#Visit
		allowed := true
		flag.Visit(func(f *flag.Flag) {
			if f.Name != "config" && f.Name != "side" && f.Name != "authorization" {
				allowed = false
			}
		})
		if !allowed {
			fmt.Fprintln(os.Stderr, "config cannot be combined with operational flags")
			os.Exit(2)
		}
		raw, err := configBytes(*configPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		options, err = sensorc1.ParseRetainedStageConfig(raw, live.Side, live.Authorization)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
	if flag.NArg() != 0 || len(live.Sensors) == 0 {
		fmt.Fprintln(os.Stderr, "explicit sensor roster required; no positional arguments")
		os.Exit(2)
	}

	// Progress counters are observations of work, not proof of custody or
	// authorization to reclaim. Preserve the existing machine-readable keys.
	live.Report = func(p sensorc1.LiveProgress) {
		fmt.Printf("PATHFINDER_RETAINED side=%s completed=%d records=%d deferred=%d retention_blocked=%d\n", p.Side, p.Completed, p.Records, p.Deferred, p.RetentionBlocked)
	}
	options.ReportReclaim = func(examined, deferred, completed, records, replayed int64) {
		fmt.Printf("PATHFINDER_RETAINED_RECLAIM examined=%d deferred=%d completed=%d records=%d replayed=%d\n", examined, deferred, completed, records, replayed)
	}

	// Pass cancellation into the runtime so it can stop dispatching work.
	// Durability and in-flight transaction recovery belong to the runtime.
	// https://pkg.go.dev/os/signal#NotifyContext
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := sensorc1.RunRetainedStage(ctx, options); err != nil {
		fmt.Fprintln(os.Stderr, "PATHFINDER_RETAINED_FAILED:", err)
		os.Exit(1)
	}
}
