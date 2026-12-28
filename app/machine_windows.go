//go:build windows

package main

import (
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

var kernel32 = syscall.NewLazyDLL("kernel32.dll")

type memStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

func totalRAM() uint64 {
	var m memStatusEx
	m.Length = uint32(unsafe.Sizeof(m))
	r, _, _ := kernel32.NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&m)))
	if r == 0 {
		return 0
	}
	return m.TotalPhys
}

func cpuName() string {
	if n := os.Getenv("PROCESSOR_IDENTIFIER"); n != "" {
		return n
	}
	return "x86-64"
}

func hasVulkan() bool {
	return exists(filepath.Join(os.Getenv("SystemRoot"), "System32", "vulkan-1.dll"))
}

func freeBytes(dir string) int64 {
	for d := dir; ; {
		p, err := syscall.UTF16PtrFromString(d)
		if err == nil {
			var free, total, totalFree uint64
			r, _, _ := kernel32.NewProc("GetDiskFreeSpaceExW").Call(uintptr(unsafe.Pointer(p)),
				uintptr(unsafe.Pointer(&free)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&totalFree)))
			if r != 0 {
				return int64(free)
			}
		}
		up := filepath.Dir(d)
		if up == d {
			return 0
		}
		d = up
	}
}
