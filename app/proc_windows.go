//go:build windows

package main

import (
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"time"
)

const (
	createNewProcessGroup = 0x00000200
	createNoWindow        = 0x08000000
	stillActive           = 259
)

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
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNewProcessGroup | createNoWindow}
	if err := c.Start(); err != nil {
		return 0, err
	}
	pid := c.Process.Pid
	c.Process.Release()
	return pid, nil
}

func pidAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := syscall.OpenProcess(0x1000, false, uint32(pid)) // PROCESS_QUERY_LIMITED_INFORMATION
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	var code uint32
	if syscall.GetExitCodeProcess(h, &code) != nil {
		return false
	}
	return code == stillActive
}

func killTree(pid int) {
	if pid <= 0 {
		return
	}
	c := exec.Command("taskkill", "/PID", strconv.Itoa(pid), "/T", "/F")
	hideWindow(c)
	c.Run()
	for i := 0; i < 40 && pidAlive(pid); i++ {
		time.Sleep(250 * time.Millisecond)
	}
}

func hideWindow(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }

// ownGroup prepares a program that killTree may have to end. Windows finds a program's children by
// their parent, so no group is needed; the program keeps a console, which is only hidden.
func ownGroup(c *exec.Cmd) { hideWindow(c) }

// procStamp: when a process was started, in a form that never changes while it lives and that no
// later process with the same number shares ("" when there is no such process).
func procStamp(pid int) string {
	if pid <= 0 {
		return ""
	}
	h, err := syscall.OpenProcess(0x1000, false, uint32(pid)) // PROCESS_QUERY_LIMITED_INFORMATION
	if err != nil {
		return ""
	}
	defer syscall.CloseHandle(h)
	var created, exited, kernel, user syscall.Filetime
	if syscall.GetProcessTimes(h, &created, &exited, &kernel, &user) != nil {
		return ""
	}
	return strconv.FormatInt(created.Nanoseconds(), 10)
}
