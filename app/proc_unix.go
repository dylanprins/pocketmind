//go:build !windows

package main

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// startDetached starts a program that keeps running after Pocketmind exits; its output goes to a log file.
func startDetached(logPath string, env []string, dir string, name string, args ...string) (int, error) {
	logf, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return 0, err
	}
	defer logf.Close()
	c := exec.Command(name, args...)
	c.Stdout, c.Stderr, c.Dir = logf, logf, dir
	if env != nil {
		c.Env = env
	}
	ownGroup(c)
	if err := c.Start(); err != nil {
		return 0, err
	}
	pid := c.Process.Pid
	go c.Wait() // do not leave a zombie while this program lives
	return pid, nil
}

func pidAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	return syscall.Kill(pid, 0) == nil
}

// killTree stops a program and what it started (it was made the leader of its own group).
func killTree(pid int) {
	if pid <= 0 {
		return
	}
	syscall.Kill(-pid, syscall.SIGTERM)
	syscall.Kill(pid, syscall.SIGTERM)
	for i := 0; i < 40 && pidAlive(pid); i++ {
		time.Sleep(250 * time.Millisecond)
	}
	syscall.Kill(-pid, syscall.SIGKILL)
	syscall.Kill(pid, syscall.SIGKILL)
}

func hideWindow(c *exec.Cmd) {}

// ownGroup makes a program the leader of its own group, so killTree also ends what it starts.
func ownGroup(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

// procStamp: when a process was started, in a form that never changes while it lives and that no
// later process with the same number shares ("" when there is no such process).
func procStamp(pid int) string {
	if pid <= 0 {
		return ""
	}
	if b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat"); err == nil { // Linux: ticks since the start of the computer
		s := string(b)
		if i := strings.LastIndex(s, ")"); i >= 0 { // the name may hold spaces; the fields count from after it
			if f := strings.Fields(s[i+1:]); len(f) > 19 {
				return f[19]
			}
		}
		return ""
	}
	return out("ps", "-o", "lstart=", "-p", strconv.Itoa(pid)) // Mac: the moment it was started
}
