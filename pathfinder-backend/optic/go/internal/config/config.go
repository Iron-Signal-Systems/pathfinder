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
	Processing Processing `json:"processing"`
	ValidityDays ValidityDays `json:"validity_days"`
	RetentionDays RetentionDays `json:"retention_days"`
	Maintenance *Maintenance `json:"maintenance,omitempty"`
	Correlation Correlation `json:"correlation"`
	Assessment Assessment `json:"assessment"`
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
	RequireRacct bool `json:"require_racct"` // false: host-only adaptive pressure; true: require jail accounting and limits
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

type Processing struct {
	MaxBatchRecords int `json:"max_batch_records"`
	MaxBatchMiB int `json:"max_batch_mib"`
	OperationTimeoutSeconds int `json:"operation_timeout_seconds"`
}

type ValidityDays struct {
	IPAddress int `json:"ip_address"`
	Endpoint int `json:"endpoint"`
	NetworkRange int `json:"network_range"`
	Domain int `json:"domain"`
	URL int `json:"url"`
	FileHash int `json:"file_hash"`
	Certificate int `json:"certificate"`
}

type RetentionDays struct {
 // Zero (including omission) disables projection deletion until explicitly configured.
 Observations int `json:"observations,omitempty"`
	Assertions int `json:"assertions"`
	SourceArtifacts int `json:"source_artifacts"`
	ProcessingHistory int `json:"processing_history"`
	CompletedWork int `json:"completed_work"`
	Assessments int `json:"assessments"`
	RuntimeLogs int `json:"runtime_logs"`
}

// Maintenance is independent of the retired observation correlation policy.
type Maintenance struct {
	IntervalSeconds int `json:"interval_seconds"`
	BatchRecords int `json:"batch_records"`
}

// MaintenancePolicy retains compatibility with revision 27 installations.
// New configurations set an explicit independent maintenance policy.
func (c Config) MaintenancePolicy() Maintenance {
	if c.Maintenance != nil { return *c.Maintenance }
	return Maintenance{IntervalSeconds: c.Correlation.ObservationRefreshSeconds, BatchRecords: min(c.Correlation.BatchRecords,4096)}
}

type Correlation struct {
	ObservationRefreshSeconds int `json:"observation_refresh_seconds"`
	BatchRecords int `json:"batch_records"`
	MaxBatchMiB int `json:"max_batch_mib"`
	// Zero means all available history, not unlimited materialization.
	// A pointer distinguishes an explicitly chosen zero from an omitted key.
	LookbackDays *int `json:"lookback_days"`
	OperationTimeoutSeconds int `json:"operation_timeout_seconds"`
}

type Assessment struct {
	RefreshSeconds int `json:"refresh_seconds"`
	GroupingHours int `json:"grouping_hours"`
	ReopenHours int `json:"reopen_hours"`
}

var configKey = regexp.MustCompile("^[a-z][a-z0-9_]*$")
var poolName = regexp.MustCompile("^[A-Za-z][A-Za-z0-9_.:-]{0,254}$")

// Decode accepts a bounded, single JSON object with no unknown, duplicate,
// noncanonical or null fields. Omitted require_racct means adaptive mode.
func Decode(r io.Reader) (Config, error) {
	var c Config
	data, err := io.ReadAll(io.LimitReader(r, MaxConfigBytes+1))
	if err != nil { return c, err }
	if len(data) > MaxConfigBytes { return c, fmt.Errorf("configuration exceeds size limit") }
	if err = checkObject(data); err != nil { return c, err }
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err = d.Decode(&c); err != nil { return Config{}, err }
	if c.Version == 2 {
		var fields map[string]json.RawMessage
		if err = json.Unmarshal(data, &fields); err != nil { return Config{}, err }
		for _, key := range []string{"correlation", "assessment"} {
			if _, ok := fields[key]; ok { return Config{}, fmt.Errorf("retired foundation field %s", key) }
		}
		for group, retired := range map[string][]string{"workers":{"incremental","historical","assessment"}, "retention_days":{"observations","assessments"}} {
			var nested map[string]json.RawMessage
			if err = json.Unmarshal(fields[group], &nested); err != nil { return Config{}, err }
			for _, key := range retired {
				if _, ok := nested[key]; ok { return Config{}, fmt.Errorf("retired foundation field %s.%s", group,key) }
			}
		}
	}
	if err = c.Validate(); err != nil { return Config{}, err }
	return c, nil
}

// checkObject walks the JSON tokens before decoding into structs. Reject
// duplicate keys and noncanonical key spelling before strict struct decoding.
func checkObject(data []byte) error { return checkJSON(data, false) }

func checkJSON(data []byte, allowArrays bool) error {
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
			if !allowArrays { return fmt.Errorf("arrays are not supported in configuration version 1 foundation") }
			for d.More() { if err := visit(depth+1); err != nil { return err } }
			_, err := d.Token(); return err
		}
		return nil
	}
	if err := visit(0); err != nil { return err }
	if _, err := d.Token(); err != io.EOF { return fmt.Errorf("configuration must contain one JSON value") }
	return nil
}

// Validate checks internal consistency only. Installer discovery and measured
// host resource measurement are separate mandatory steps; hard enforcement is optional.
func (c Config) Validate() error {
	if c.Version != 1 && c.Version != 2 { return fmt.Errorf("unsupported configuration version %d", c.Version) }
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
	workers := []WorkerRange{c.Workers.Acquisition,c.Workers.Processing,c.Workers.Database,c.Workers.Lifecycle,c.Workers.Maintenance}
	if c.Version == 1 { workers = append(workers,c.Workers.Incremental,c.Workers.Historical,c.Workers.Assessment) }
	for _, w := range workers {
		if w.Min < 1 || w.Max < w.Min || w.Max > 16 { return fmt.Errorf("invalid worker range") }
	}
	p := c.Processing
	if p.MaxBatchMiB > 64 || !validBatch(p.MaxBatchRecords, p.MaxBatchMiB, p.OperationTimeoutSeconds) {
		return fmt.Errorf("invalid processing batch bounds")
	}
	for _, n := range []int{c.ValidityDays.IPAddress,c.ValidityDays.Endpoint,c.ValidityDays.NetworkRange,c.ValidityDays.Domain,c.ValidityDays.URL,c.ValidityDays.FileHash,c.ValidityDays.Certificate} {
		if n < 1 || n > 36500 { return fmt.Errorf("invalid fallback validity") }
	}
	retention := []int{c.RetentionDays.Assertions,c.RetentionDays.SourceArtifacts,c.RetentionDays.ProcessingHistory,c.RetentionDays.CompletedWork,c.RetentionDays.RuntimeLogs}
	if c.Version == 1 { retention = append(retention,c.RetentionDays.Assessments) }
	for _, n := range retention {
		if n < 1 || n > 36500 { return fmt.Errorf("invalid retention period") }
	}
	if c.RetentionDays.Observations<0||c.RetentionDays.Observations>36500{return fmt.Errorf("invalid observation retention period")}
	if c.Maintenance != nil && (c.Maintenance.IntervalSeconds < 1 || c.Maintenance.IntervalSeconds > 86400 || c.Maintenance.BatchRecords < 1 || c.Maintenance.BatchRecords > 4096) {
		return fmt.Errorf("invalid maintenance policy")
	}
	if c.Version == 2 {
		if c.Maintenance == nil || c.Correlation != (Correlation{}) || c.Assessment != (Assessment{}) || c.Workers.Incremental != (WorkerRange{}) || c.Workers.Historical != (WorkerRange{}) || c.Workers.Assessment != (WorkerRange{}) || c.RetentionDays.Observations != 0 || c.RetentionDays.Assessments != 0 {
			return fmt.Errorf("version 2 requires maintenance and excludes retired correlation settings")
		}
		if int64(p.MaxBatchMiB) > c.Resources.MemoryMiB { return fmt.Errorf("batch byte bound exceeds memory budget") }
		return nil
	}
	q := c.Correlation
	if !validBatch(q.BatchRecords, q.MaxBatchMiB, q.OperationTimeoutSeconds) ||
		q.ObservationRefreshSeconds < 1 || q.ObservationRefreshSeconds > 86400 ||
		q.LookbackDays == nil || *q.LookbackDays < 0 || *q.LookbackDays > 36500 {
		return fmt.Errorf("invalid correlation policy")
	}
	a := c.Assessment
	if a.RefreshSeconds < 1 || a.RefreshSeconds > 86400 || a.GroupingHours < 1 ||
		a.GroupingHours > 8760 || a.ReopenHours < 1 || a.ReopenHours > 8760 {
		return fmt.Errorf("invalid assessment policy")
	}
	if int64(p.MaxBatchMiB) > c.Resources.MemoryMiB || int64(q.MaxBatchMiB) > c.Resources.MemoryMiB {
		return fmt.Errorf("batch byte bound exceeds memory budget")
	}
	return nil
}

func validBatch(records, mib, timeout int) bool {
	return records >= 1 && records <= 1000000 && mib >= 1 && mib <= 1024 &&
		timeout >= 1 && timeout <= 86400
}
