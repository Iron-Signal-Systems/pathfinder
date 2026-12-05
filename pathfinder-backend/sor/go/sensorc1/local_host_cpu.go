package sensorc1

import "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/hostcpu"

type localCPUSample struct {busy float64;known bool;sequence uint64}
func localHostCPU()localCPUSample{
 s:=hostcpu.Read()
 return localCPUSample{s.Busy,s.Known,s.Sequence}
}
