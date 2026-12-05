//go:build !freebsd || !amd64

package sensorc1

func nativeHostCPUCounters()(uint64,uint64,bool){return 0,0,false}
