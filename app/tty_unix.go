//go:build !windows

package main

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
)

var ttySaved string

// ttyRaw makes the terminal hand over each key as it is pressed; ttyRestore puts it back.
func ttyRaw() {
	c := exec.Command("stty", "-g")
	c.Stdin = os.Stdin
	if b, err := c.Output(); err == nil {
		ttySaved = strings.TrimSpace(string(b))
	}
	c = exec.Command("stty", "-echo", "-icanon", "min", "1", "time", "0")
	c.Stdin = os.Stdin
	c.Run()
}

func ttyRestore() {
	arg := "sane"
	if ttySaved != "" {
		arg = ttySaved
	}
	c := exec.Command("stty", arg)
	c.Stdin = os.Stdin
	c.Run()
}

func ttySize() (rows, cols int) {
	c := exec.Command("stty", "size")
	c.Stdin = os.Stdin
	if b, err := c.Output(); err == nil {
		f := strings.Fields(string(b))
		if len(f) == 2 {
			rows, _ = strconv.Atoi(f[0])
			cols, _ = strconv.Atoi(f[1])
		}
	}
	if rows < 10 || cols < 40 {
		return 24, 80
	}
	return
}

func ttyUnicode() bool {
	l := os.Getenv("LC_ALL") + os.Getenv("LC_CTYPE") + os.Getenv("LANG")
	return strings.Contains(strings.ToUpper(l), "UTF") || os.Getenv("TERM_PROGRAM") != ""
}

// stdinReady: is another key already waiting?
func stdinReady() bool {
	c := exec.Command("sh", "-c", "IFS= read -r -t 0 _x 2>/dev/null")
	c.Stdin = os.Stdin
	return false && c.Run() == nil // arrow keys arrive in one piece; treat a lone Esc as Esc
}

func ttyColours() {}
