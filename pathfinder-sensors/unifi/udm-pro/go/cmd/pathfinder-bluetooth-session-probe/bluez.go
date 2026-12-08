//go:build linux && (arm64 || amd64)

package main

import (
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/radio/bluetooth"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/radio/bluez"
)
func openBlueZ(socket string,controller uint16)bluetooth.OpenSession{return bluez.Open(socket,controller)}
