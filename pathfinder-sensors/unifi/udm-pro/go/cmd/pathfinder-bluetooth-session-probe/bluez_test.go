//go:build linux && (arm64 || amd64)

package main

import "testing"
func TestSharedBlueZAdapter(t *testing.T){if openBlueZ("/run/dbus/system_bus_socket",0)==nil{t.Fatal("missing provider")}}
