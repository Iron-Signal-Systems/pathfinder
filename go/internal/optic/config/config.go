// Package config defines the initial OPTIC configuration contract.
// It performs no network, database, filesystem provisioning or host mutations.
package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
)

const MaxConfigBytes = 1 << 20

type Config struct {
	Version int `json:"version"`
	Storage Storage `json:"storage"`
	Resources Resources `json:"resources"`
	Workers Workers `json:"workers"`
}

type Storage struct {
	PoolRole string `json:"pool_role"`
	PoolName string `json:"pool_name"`
	QuotaGiB int64 `json:"quota_gib"`
	DatabaseGiB int64 `json:"database_gib"`
	ArtifactsGiB int64 `json:"artifacts_gib"`
	StagingGiB int64 `json:"staging_gib"`
	JailGiB int64 `json:"jail_gib"`
	RuntimeGiB int64 `json:"runtime_gib"`
	RecoveryGiB int64 `json:"recovery_gib"`
	WarningPercent int `json:"warning_percent"`
	HighPercent int `json:"high_percent"`
	CriticalPercent int `json:"critical_percent"`
}

type Resources struct {
	HostCPUPercent int `json:"host_cpu_percent"`
	MemoryMiB int64 `json:"memory_mib"`
}

type WorkerRange struct {
	Min int `json:"min"`
	Max int `json:"max"`
}

type Workers struct {
	Acquisition WorkerRange `json:"acquisition"`
	Processing WorkerRange `json:"processing"`
	Database WorkerRange `json:"database"`
	Lifecycle WorkerRange `json:"lifecycle"`
	Incremental WorkerRange `json:"incremental"`
	Historical WorkerRange `json:"historical"`
	Assessment WorkerRange `json:"assessment"`
	Maintenance WorkerRange `json:"maintenance"`
}

var configKey = regexp.MustCompile("^[a-z][a-z0-9_]*$")
var poolName = regexp.MustCompile("^[A-Za-z][A-Za-z0-9_.:-]{0,254}$")

// Decode accepts a bounded, single JSON object with no unknown, duplicate,
// noncanonical or null fields. The initial slice has no implicit defaults.
func Decode(r io.Reader) (Config, error) {
	var c Config
	data, err := io.ReadAll(io.LimitReader(r, MaxConfigBytes+1))
	if err != nil { return c, err }
	if len(data) > MaxConfigBytes { return c, fmt.Errorf("configuration exceeds size limit") }
	if err = checkObject(data); err != nil { return c, err }
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err = d.Decode(&c); err != nil { return Config{}, err }
	if err = c.Validate(); err != nil { return Config{}, err }
	return c, nil
}

// checkObject walks the JSON tokens before decoding into structs. Reject
// duplicate keys and noncanonical key spelling before strict struct decoding.
func checkObject(data []byte) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var visit func(int) error
	visit = func(depth int) error {
		if depth > 8 { return fmt.Errorf("configuration nesting exceeds limit") }
		t, err := d.Token()
		if err != nil { return err }
		if t == nil { return fmt.Errorf("null configuration value") }
		switch t {
		case json.Delim('{'):
			seen := map[string]bool{}
			for d.More() {
				k, err := d.Token()
				if err != nil { return err }
				key, ok := k.(string)
				if !ok || !configKey.MatchString(key) { return fmt.Errorf("invalid configuration key") }
				if seen[key] { return fmt.Errorf("duplicate configuration key %q", key) }
				seen[key] = true
				if err := visit(depth+1); err != nil { return err }
			}
			_, err := d.Token()
			return err
		case json.Delim('['):
			return fmt.Errorf("arrays are not supported in configuration version 1 foundation")
		}
		return nil
	}
	if err := visit(0); err != nil { return err }
	if _, err := d.Token(); err != io.EOF { return fmt.Errorf("configuration must contain one JSON value") }
	return nil
}

// Validate checks internal consistency only. Installer discovery and measured
// host resource enforcement are separate, mandatory steps.
func (c Config) Validate() error {
	if c.Version != 1 { return fmt.Errorf("unsupported configuration version %d", c.Version) }
	s := c.Storage
	if s.PoolRole != "warm" || !poolName.MatchString(s.PoolName) { return fmt.Errorf("a named warm storage pool is required") }
	if s.QuotaGiB < 1 || s.QuotaGiB > 1<<30 { return fmt.Errorf("invalid storage quota") }
	remaining := s.QuotaGiB
	for _, n := range []int64{s.DatabaseGiB,s.ArtifactsGiB,s.StagingGiB,s.JailGiB,s.RuntimeGiB,s.RecoveryGiB} {
		if n <= 0 || n > remaining { return fmt.Errorf("storage budgets exceed quota or are not positive") }
		remaining -= n
	}
	if s.WarningPercent < 1 || s.WarningPercent >= s.HighPercent || s.HighPercent >= s.CriticalPercent || s.CriticalPercent >= 100 { return fmt.Errorf("invalid storage pressure thresholds") }
	if c.Resources.HostCPUPercent < 1 || c.Resources.HostCPUPercent > 100 || c.Resources.MemoryMiB < 1 || c.Resources.MemoryMiB > 1<<30 { return fmt.Errorf("invalid resource budget") }
	for _, w := range []WorkerRange{c.Workers.Acquisition,c.Workers.Processing,c.Workers.Database,c.Workers.Lifecycle,c.Workers.Incremental,c.Workers.Historical,c.Workers.Assessment,c.Workers.Maintenance} {
		if w.Min < 1 || w.Max < w.Min || w.Max > 16 { return fmt.Errorf("invalid worker range") }
	}
	return nil
}
