//go:build windows

package main

import (
	"sync"
	"unsafe"
)

// ramUse: memory in use and in total, in bytes.
func ramUse() (used, total uint64) {
	var m memStatusEx
	m.Length = uint32(unsafe.Sizeof(m))
	if r, _, _ := kernel32.NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&m))); r == 0 {
		return 0, 0
	}
	return m.TotalPhys - m.AvailPhys, m.TotalPhys
}

var (
	cpuMu             sync.Mutex
	cpuIdle, cpuTotal uint64
)

// cpuLoad: how busy the processor is, 0-100: the share of time not idle since the last time this was asked.
func cpuLoad() int {
	var idle, kern, user [2]uint32 // FILETIME: low and high half
	if r, _, _ := kernel32.NewProc("GetSystemTimes").Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kern)), uintptr(unsafe.Pointer(&user))); r == 0 {
		return 0
	}
	v := func(f [2]uint32) uint64 { return uint64(f[1])<<32 | uint64(f[0]) }
	total, id := v(kern)+v(user), v(idle) // "kernel" time includes the idle time
	cpuMu.Lock()
	defer cpuMu.Unlock()
	dt, di := total-cpuTotal, id-cpuIdle
	first := cpuTotal == 0
	cpuTotal, cpuIdle = total, id
	if first || dt == 0 || di > dt {
		return 0
	}
	return int(100 * (dt - di) / dt)
}

func macGPULoad() int { return -1 }
