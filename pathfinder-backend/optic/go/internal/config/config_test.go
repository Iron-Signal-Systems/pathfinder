package config

import (
	"encoding/json"
	"strings"
	"testing"
)

const valid = `{
  "version": 1,
  "storage": {
    "pool_role": "warm",
    "pool_name": "work",
    "quota_gib": 250,
    "database_gib": 100,
    "artifacts_gib": 100,
    "staging_gib": 10,
    "jail_gib": 10,
    "runtime_gib": 5,
    "recovery_gib": 25,
    "warning_percent": 75,
    "high_percent": 85,
    "critical_percent": 90
  },
  "resources": {
    "host_cpu_percent": 25,
    "memory_mib": 8192
  },
  "workers": {
    "acquisition": {
      "min": 1,
      "max": 4
    },
    "processing": {
      "min": 1,
      "max": 4
    },
    "database": {
      "min": 1,
      "max": 2
    },
    "lifecycle": {
      "min": 1,
      "max": 2
    },
    "incremental": {
      "min": 1,
      "max": 4
    },
    "historical": {
      "min": 1,
      "max": 4
    },
    "assessment": {
      "min": 1,
      "max": 4
    },
    "maintenance": {
      "min": 1,
      "max": 1
    }
  },
  "processing": {
    "max_batch_records": 5000,
    "max_batch_mib": 16,
    "operation_timeout_seconds": 120
  },
  "validity_days": {
    "ip_address": 7,
    "endpoint": 14,
    "network_range": 30,
    "domain": 30,
    "url": 90,
    "file_hash": 365,
    "certificate": 365
  },
  "retention_days": {
    "assertions": 1095,
    "source_artifacts": 365,
    "processing_history": 365,
    "completed_work": 7,
    "assessments": 1095,
    "runtime_logs": 30
  },
  "correlation": {
    "observation_refresh_seconds": 1800,
    "batch_records": 25000,
    "max_batch_mib": 16,
    "lookback_days": 0,
    "operation_timeout_seconds": 120
  },
  "assessment": {
    "refresh_seconds": 300,
    "grouping_hours": 24,
    "reopen_hours": 72
  }
}
`

func TestDecode(t *testing.T) {
	c, err := Decode(strings.NewReader(valid))
	if err != nil {
		t.Fatal(err)
	}
	if c.Storage.PoolRole != "warm" || c.Storage.QuotaGiB != 250 ||
		c.Resources.HostCPUPercent != 25 || c.Workers.Historical.Max != 4 ||
		c.Correlation.LookbackDays == nil || *c.Correlation.LookbackDays != 0 || c.ValidityDays.Domain != 30 {
		t.Fatalf("unexpected parsed configuration: %+v", c)
	}
}

func TestRejectInvalidConfig(t *testing.T) {
	for _, tc := range []struct {
		name string
		input string
	}{
		{"fast pool", strings.Replace(valid, `"warm"`, `"fast"`, 1)},
		{"over budget", strings.Replace(valid, `"quota_gib": 250`, `"quota_gib": 249`, 1)},
		{"bad thresholds", strings.Replace(valid, `"warning_percent": 75`, `"warning_percent": 95`, 1)},
		{"unknown key", strings.Replace(valid, `"version": 1`, `"version": 1, "direct_sor_access": true`, 1)},
		{"duplicate key", strings.Replace(valid, `"version": 1`, `"version": 1, "version": 1`, 1)},
		{"case alias", strings.Replace(valid, `"version"`, `"Version"`, 1)},
		{"null", strings.Replace(valid, `"memory_mib": 8192`, `"memory_mib": null`, 1)},
		{"cpu range", strings.Replace(valid, `"host_cpu_percent": 25`, `"host_cpu_percent": 101`, 1)},
		{"worker range", strings.Replace(valid, `"max": 4`, `"max": 17`, 1)},
		{"missing lookback", strings.Replace(valid, `"lookback_days": 0,`, "", 1)},
		{"negative validity", strings.Replace(valid, `"ip_address": 7`, `"ip_address": -1`, 1)},
		{"zero retention", strings.Replace(valid, `"assertions": 1095`, `"assertions": 0`, 1)},
		{"zero batch", strings.Replace(valid, `"max_batch_records": 5000`, `"max_batch_records": 0`, 1)},
		{"invalid interval", strings.Replace(valid, `"observation_refresh_seconds": 1800`, `"observation_refresh_seconds": 0`, 1)},
		{"trailing data", valid + "{}"},
		{"oversize", strings.Repeat(" ", MaxConfigBytes+1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Decode(strings.NewReader(tc.input)); err == nil {
				t.Fatal("expected validation failure")
			}
		})
	}
}

func TestOptionalRacct(t *testing.T){
 c,e:=Decode(strings.NewReader(valid));if e!=nil||c.Resources.RequireRacct{t.Fatal(c,e)}
 c,e=Decode(strings.NewReader(strings.Replace(valid,"\"host_cpu_percent\": 25","\"require_racct\": true, \"host_cpu_percent\": 25",1)));if e!=nil||!c.Resources.RequireRacct{t.Fatal(c,e)}
}

func TestIndependentMaintenancePolicy(t *testing.T) {
	c, e := Decode(strings.NewReader(valid))
	if e != nil { t.Fatal(e) }
	if got := c.MaintenancePolicy(); got.IntervalSeconds != 1800 || got.BatchRecords != 4096 { t.Fatal(got) }
	explicit := strings.Replace(valid, `"version": 1`, `"version": 1, "maintenance":{"interval_seconds":60,"batch_records":1024}`, 1)
	c, e = Decode(strings.NewReader(explicit))
	if e != nil { t.Fatal(e) }
	if got := c.MaintenancePolicy(); got.IntervalSeconds != 60 || got.BatchRecords != 1024 { t.Fatal(got) }
	for _, bad := range []string{
		strings.Replace(explicit, `"interval_seconds":60`, `"interval_seconds":0`,1),
		strings.Replace(explicit, `"batch_records":1024`, `"batch_records":4097`,1),
		strings.Replace(explicit, `"batch_records":1024`, `"batch_records":0`,1),
	} {
		if _, e := Decode(strings.NewReader(bad)); e == nil { t.Fatal("accepted invalid maintenance policy") }
	}
}

func TestThreatOnlyFoundation(t *testing.T) {
	var data map[string]json.RawMessage
	if e:=json.Unmarshal([]byte(valid),&data);e!=nil{t.Fatal(e)}
	data["version"]=json.RawMessage("2")
	data["maintenance"]=json.RawMessage(`{"interval_seconds":1800,"batch_records":4096}`)
	delete(data,"correlation");delete(data,"assessment")
	for group,keys:=range map[string][]string{"workers":{"incremental","historical","assessment"},"retention_days":{"observations","assessments"}} {
		var nested map[string]json.RawMessage
		if e:=json.Unmarshal(data[group],&nested);e!=nil{t.Fatal(e)}
		for _,key:=range keys{delete(nested,key)}
		b,e:=json.Marshal(nested);if e!=nil{t.Fatal(e)};data[group]=b
	}
	b,e:=json.Marshal(data);if e!=nil{t.Fatal(e)}
	c,e:=Decode(strings.NewReader(string(b)));if e!=nil||c.Version!=2||c.MaintenancePolicy().BatchRecords!=4096{t.Fatal(c,e)}
	for _,key:=range []string{"correlation","assessment"}{
		data[key]=json.RawMessage("{}")
		b,e=json.Marshal(data);if e!=nil{t.Fatal(e)}
		if _,e=Decode(strings.NewReader(string(b)));e==nil{t.Fatal("retired field accepted",key)}
		delete(data,key)
	}
	var workers map[string]json.RawMessage
	if e=json.Unmarshal(data["workers"],&workers);e!=nil{t.Fatal(e)}
	workers["historical"]=json.RawMessage(`{"min":0,"max":0}`)
	b,e=json.Marshal(workers);if e!=nil{t.Fatal(e)};data["workers"]=b
	b,e=json.Marshal(data);if e!=nil{t.Fatal(e)}
	if _,e=Decode(strings.NewReader(string(b)));e==nil{t.Fatal("retired worker accepted")}
	delete(workers,"historical");b,e=json.Marshal(workers);if e!=nil{t.Fatal(e)};data["workers"]=b
	delete(data,"maintenance");b,e=json.Marshal(data);if e!=nil{t.Fatal(e)}
	if _,e=Decode(strings.NewReader(string(b)));e==nil{t.Fatal("missing maintenance accepted")}
}
