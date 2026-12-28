//go:build windows

package main

import (
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// procMiB: how much memory a running program really uses, in MiB: its own, plus its graphics
// memory on an NVIDIA card (Windows does not count that as the program's memory).
func procMiB(pid int) int {
	if pid <= 0 {
		return 0
	}
	total := 0
	c := exec.Command("tasklist", "/FI", "PID eq "+strconv.Itoa(pid), "/FO", "CSV", "/NH")
	hideWindow(c)
	if b, err := c.Output(); err == nil {
		f := strings.Split(strings.TrimSpace(string(b)), `","`)
		if len(f) >= 5 {
			kb, _ := strconv.Atoi(regexp.MustCompile(`\D`).ReplaceAllString(f[4], ""))
			total += kb / 1024
		}
	}
	c = exec.Command("nvidia-smi", "--query-compute-apps=pid,used_memory", "--format=csv,noheader,nounits")
	hideWindow(c)
	if b, err := c.Output(); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			f := strings.Split(l, ",")
			if len(f) == 2 && strings.TrimSpace(f[0]) == strconv.Itoa(pid) {
				mb, _ := strconv.Atoi(strings.TrimSpace(f[1]))
				total += mb
			}
		}
	}
	return total
}
