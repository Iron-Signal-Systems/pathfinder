package config

import (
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
  }
}
`

func TestDecode(t *testing.T) {
	c, err := Decode(strings.NewReader(valid))
	if err != nil {
		t.Fatal(err)
	}
	if c.Storage.PoolRole != "warm" || c.Storage.QuotaGiB != 250 ||
		c.Resources.HostCPUPercent != 25 || c.Workers.Historical.Max != 4 {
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
