package source

import "testing"

func TestRegistry(t *testing.T) {
	a := Adapter{Key: "fixture", Endpoint: "https://feed.example.test/list", Snapshot: true}
	c := Collection{Provider: "fixture", Key: "networks", Adapter: a.Key, Endpoint: a.Endpoint, Enabled: true, PolicyRef: "approved-v1", CommercialUse: Allowed, Redistribution: Unknown, ScheduleSeconds: 3600, TimeoutSeconds: 30, RetrySeconds: 60, MaxBytes: 1024, MaxExpandedBytes: 4096}
	if err := Validate([]Collection{c}, []Adapter{a}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		edit func(*Collection)
	}{
		{"unknown rights", func(v *Collection) { v.CommercialUse = Unknown }},
		{"no approval", func(v *Collection) { v.PolicyRef = "" }},
		{"unknown adapter", func(v *Collection) { v.Adapter = "other" }},
		{"alternate endpoint", func(v *Collection) { v.Endpoint = "https://other.example.test/list" }},
		{"local IP", func(v *Collection) { v.Endpoint = "https://127.0.0.1/list" }},
		{"userinfo", func(v *Collection) { v.Endpoint = "https://secret@feed.example.test/list" }},
		{"query secret", func(v *Collection) { v.Endpoint = a.Endpoint + "?token=secret" }},
		{"http", func(v *Collection) { v.Endpoint = "http://feed.example.test/list" }},
		{"byte bounds", func(v *Collection) { v.MaxExpandedBytes = 1 }},
		{"timeout", func(v *Collection) { v.TimeoutSeconds = 4000 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := c
			tc.edit(&v)
			if Validate([]Collection{v}, []Adapter{a}) == nil {
				t.Fatal("accepted invalid collection")
			}
		})
	}
	if Validate([]Collection{c, c}, []Adapter{a}) == nil {
		t.Fatal("accepted duplicate collection")
	}
	c.Enabled = false
	c.CommercialUse = Unknown
	c.PolicyRef = ""
	c.Endpoint = ""
	c.Adapter = "future"
	if err := Validate([]Collection{c}, nil); err != nil {
		t.Fatal(err)
	}
}
