package main

import (
	"os"
	"os/exec"
)

// runLogged runs a program, waits for it, appends its output to a log file and returns the output.
func runLogged(log string, env []string, name string, args ...string) (string, error) {
	c := exec.Command(name, args...)
	if env != nil {
		c.Env = env
	}
	hideWindow(c)
	b, err := c.CombinedOutput()
	if f, e := os.OpenFile(log, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); e == nil {
		f.Write(b)
		f.Close()
	}
	return string(b), err
}
