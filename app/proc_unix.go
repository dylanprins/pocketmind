//go:build !windows

package main

import (
	"os"
	"os/exec"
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
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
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
