//go:build !windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

func totalRAM() uint64 {
	if runtime.GOOS == "darwin" {
		n, _ := strconv.ParseUint(out("sysctl", "-n", "hw.memsize"), 10, 64)
		return n
	}
	b, _ := os.ReadFile("/proc/meminfo")
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "MemTotal:") {
			f := strings.Fields(l)
			if len(f) >= 2 {
				kb, _ := strconv.ParseUint(f[1], 10, 64)
				return kb * 1024
			}
		}
	}
	return 0
}

func cpuName() string {
	if runtime.GOOS == "darwin" {
		return out("sysctl", "-n", "machdep.cpu.brand_string")
	}
	b, _ := os.ReadFile("/proc/cpuinfo")
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "model name") {
			if i := strings.Index(l, ":"); i >= 0 {
				return strings.TrimSpace(l[i+1:])
			}
		}
	}
	return runtime.GOARCH
}

func hasVulkan() bool {
	if _, err := exec.LookPath("vulkaninfo"); err == nil {
		return true
	}
	for _, p := range []string{"/usr/lib/x86_64-linux-gnu/libvulkan.so.1", "/usr/lib64/libvulkan.so.1", "/usr/lib/libvulkan.so.1"} {
		if exists(p) {
			return true
		}
	}
	return false
}

func freeBytes(dir string) int64 {
	var st syscall.Statfs_t
	for d := dir; ; {
		if err := syscall.Statfs(d, &st); err == nil {
			return int64(st.Bavail) * int64(st.Bsize)
		}
		p := filepath.Dir(d)
		if p == d {
			return 0
		}
		d = p
	}
}
