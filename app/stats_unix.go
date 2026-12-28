//go:build !windows

package main

import (
	"os"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

var pagesRe = regexp.MustCompile(`(?m)^Pages (active|wired down|occupied by compressor):\s+(\d+)`)

// ramUse: memory in use and in total, in bytes.
func ramUse() (used, total uint64) {
	total = totalRAM()
	if runtime.GOOS == "darwin" {
		page, _ := strconv.ParseUint(out("sysctl", "-n", "vm.pagesize"), 10, 64)
		for _, m := range pagesRe.FindAllStringSubmatch(out("vm_stat"), -1) {
			n, _ := strconv.ParseUint(m[2], 10, 64)
			used += n * page
		}
		return
	}
	b, _ := os.ReadFile("/proc/meminfo")
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "MemAvailable:") {
			if f := strings.Fields(l); len(f) >= 2 {
				kb, _ := strconv.ParseUint(f[1], 10, 64)
				if kb*1024 < total {
					used = total - kb*1024
				}
			}
		}
	}
	return
}

var (
	cpuMu             sync.Mutex
	cpuIdle, cpuTotal uint64
)

// cpuLoad: how busy the processor is, 0-100, over all its cores.
func cpuLoad() int {
	if runtime.GOOS == "darwin" { // the sum of what every program uses, over the number of cores
		sum := 0.0
		for _, l := range strings.Split(out("ps", "-A", "-o", "%cpu="), "\n") {
			f, _ := strconv.ParseFloat(strings.TrimSpace(l), 64)
			sum += f
		}
		p := int(sum/float64(runtime.NumCPU()) + 0.5)
		if p > 100 {
			p = 100
		}
		return p
	}
	// Linux: the share of time not idle since the last time this was asked
	b, _ := os.ReadFile("/proc/stat")
	f := strings.Fields(strings.SplitN(string(b), "\n", 2)[0])
	if len(f) < 6 || f[0] != "cpu" {
		return 0
	}
	var total, idle uint64
	for i, v := range f[1:] {
		n, _ := strconv.ParseUint(v, 10, 64)
		total += n
		if i == 3 || i == 4 { // idle and waiting for the disk
			idle += n
		}
	}
	cpuMu.Lock()
	defer cpuMu.Unlock()
	dt, di := total-cpuTotal, idle-cpuIdle
	first := cpuTotal == 0
	cpuTotal, cpuIdle = total, idle
	if first || dt == 0 || di > dt {
		return 0
	}
	return int(100 * (dt - di) / dt)
}

var gpuRe = regexp.MustCompile(`"Device Utilization %"=(\d+)`)

// macGPULoad: how busy the Mac's graphics chip is, 0-100 (-1 when the Mac does not tell).
func macGPULoad() int {
	m := gpuRe.FindStringSubmatch(out("ioreg", "-r", "-d", "1", "-c", "IOAccelerator"))
	if m == nil {
		return -1
	}
	n, _ := strconv.Atoi(m[1])
	return n
}
