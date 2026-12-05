//go:build !linux && !freebsd && !darwin

package sensorc1
import "errors"
func lockLiveState(string)(func(),error){return nil,errors.New("C1 live: unsupported platform")}
