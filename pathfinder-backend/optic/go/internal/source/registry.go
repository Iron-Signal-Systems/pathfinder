// Package source validates approved collection schedules before acquisition.
// It does not perform DNS, HTTP, credential access or feed activation.
package source

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
)

const MaxCollections = 128

var keyPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,127}$`)
var hostnamePattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$`)

type Rights string

const (
	Unknown Rights = "UNKNOWN"
	Allowed Rights = "ALLOWED"
	Denied  Rights = "DENIED"
)

type Collection struct {
	Provider         string `json:"provider"`
	Key              string `json:"key"`
	Adapter          string `json:"adapter"`
	Enabled          bool   `json:"enabled"`
	Endpoint         string `json:"endpoint"`
	CredentialRef    string `json:"credential_ref"`
	PolicyRef        string `json:"policy_ref"`
	CommercialUse    Rights `json:"commercial_use"`
	Redistribution   Rights `json:"redistribution"`
	ScheduleSeconds  int    `json:"schedule_seconds"`
	TimeoutSeconds   int    `json:"timeout_seconds"`
	RetrySeconds     int    `json:"retry_seconds"`
	MaxBytes         int64  `json:"max_bytes"`
	MaxExpandedBytes int64  `json:"max_expanded_bytes"`
}

// Adapter identifies one compiled provider contract, including its approved
// endpoint and acquisition semantics. There is no arbitrary URL fetch adapter.
type Adapter struct {
	Key      string
	Endpoint string
	Snapshot bool
}

// Validate checks configuration only. The future transport must independently
// enforce DNS/IP, TLS, redirects, byte limits and protected credential access.
// PolicyRef identifies a separately approved record; it is not proof of rights.
func Validate(collections []Collection, adapters []Adapter) error {
	if len(collections) > MaxCollections {
		return fmt.Errorf("too many collections")
	}
	known := make(map[string]Adapter, len(adapters))
	for _, a := range adapters {
		if !keyPattern.MatchString(a.Key) || !validEndpoint(a.Endpoint) {
			return fmt.Errorf("invalid compiled adapter")
		}
		if _, ok := known[a.Key]; ok {
			return fmt.Errorf("duplicate compiled adapter")
		}
		known[a.Key] = a
	}
	seen := make(map[[2]string]bool, len(collections))
	for i, c := range collections {
		if err := validate(c, known); err != nil {
			return fmt.Errorf("collection %d: %w", i, err)
		}
		id := [2]string{c.Provider, c.Key}
		if seen[id] {
			return fmt.Errorf("duplicate collection identity")
		}
		seen[id] = true
	}
	return nil
}

func validRights(r Rights) bool { return r == Unknown || r == Allowed || r == Denied }
func validate(c Collection, known map[string]Adapter) error {
	if !keyPattern.MatchString(c.Provider) || !keyPattern.MatchString(c.Key) || !keyPattern.MatchString(c.Adapter) {
		return fmt.Errorf("invalid collection identity")
	}
	if !validRights(c.CommercialUse) || !validRights(c.Redistribution) {
		return fmt.Errorf("invalid rights state")
	}
	if c.PolicyRef != "" && !keyPattern.MatchString(c.PolicyRef) {
		return fmt.Errorf("invalid policy reference")
	}
	if c.CredentialRef != "" && !keyPattern.MatchString(c.CredentialRef) {
		return fmt.Errorf("invalid credential reference")
	}
	if c.ScheduleSeconds < 60 || c.ScheduleSeconds > 2592000 || c.TimeoutSeconds < 1 || c.TimeoutSeconds > c.ScheduleSeconds || c.RetrySeconds < 1 || c.RetrySeconds > c.ScheduleSeconds {
		return fmt.Errorf("invalid collection schedule")
	}
	if c.MaxBytes < 1 || c.MaxBytes > 1<<30 || c.MaxExpandedBytes < c.MaxBytes || c.MaxExpandedBytes > 8<<30 {
		return fmt.Errorf("invalid acquisition byte bounds")
	}
	if c.Endpoint != "" && !validEndpoint(c.Endpoint) {
		return fmt.Errorf("invalid HTTPS endpoint")
	}
	if !c.Enabled {
		return nil
	}
	a, ok := known[c.Adapter]
	if !ok || c.Endpoint != a.Endpoint {
		return fmt.Errorf("enabled collection requires compiled adapter endpoint")
	}
	if c.CommercialUse != Allowed || c.PolicyRef == "" {
		return fmt.Errorf("enabled collection requires approved use policy")
	}
	return nil
}

func validEndpoint(raw string) bool {
	if len(raw) > 2048 || strings.ContainsAny(raw, "\r\n\t\\") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Opaque != "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" || u.ForceQuery || u.Port() != "" || u.Host != u.Hostname() {
		return false
	}
	host := u.Hostname()
	if len(host) > 253 || !hostnamePattern.MatchString(host) || !strings.Contains(host, ".") || net.ParseIP(host) != nil || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".localhost") {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
	}
	return true
}
