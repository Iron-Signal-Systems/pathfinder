// Command sensor-retained-maintenance starts the independent retained storage
// maintenance owner. It is not a receiver, evidence writer, or A-slot reclaimer.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/internal/rootconfig"
	"github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/retention"
)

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

	raw, err := rootconfig.Read(*configPath)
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
