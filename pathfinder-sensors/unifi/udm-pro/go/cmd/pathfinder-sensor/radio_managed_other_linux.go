//go:build linux && !amd64 && !arm64

package main

import("context";"io")
func launchRadioProducers(managedConfig,map[string]managedLane,io.Writer,func([]string,func(context.Context)error)){}
func reportRadioHealth(managedConfig,map[string]managedLane,io.Writer){}
