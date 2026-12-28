//go:build !windows

package main

import (
	"strconv"
	"strings"
)

// procMiB: how much memory a running program really uses, in MiB.
func procMiB(pid int) int {
	if pid <= 0 {
		return 0
	}
	kb, _ := strconv.Atoi(strings.TrimSpace(out("ps", "-o", "rss=", "-p", strconv.Itoa(pid))))
	return kb / 1024
}
