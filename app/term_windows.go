//go:build windows

package main

import (
	"os"
	"os/exec"
	"strings"
)

func openBrowser(url string) {
	c := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	hideWindow(c)
	c.Start()
}

// openTerminal opens a new console window that runs the given program.
func openTerminal(dir string, args ...string) error {
	a := append([]string{"/c", "start", "Pocketmind", "/D", dir}, args...)
	c := exec.Command("cmd", a...)
	hideWindow(c)
	return c.Start()
}

// pickFolder opens the folder window of Windows and returns the chosen folder ("" when none).
func pickFolder(prompt string) string {
	ps := `Add-Type -AssemblyName System.Windows.Forms; $d = New-Object System.Windows.Forms.FolderBrowserDialog; $d.Description = '` +
		strings.ReplaceAll(prompt, "'", "''") + `'; if ($d.ShowDialog() -eq 'OK') { $d.SelectedPath }`
	c := exec.Command("powershell", "-NoProfile", "-STA", "-Command", ps)
	hideWindow(c)
	b, err := c.Output()
	if err != nil {
		return ""
	}
	f := strings.TrimSpace(string(b))
	if f != "" && isDir(f) {
		return f
	}
	return ""
}

func writeWebWrapper(self string) {
	os.MkdirAll(ai("web-bin"), 0o755)
	os.WriteFile(ai("web-bin", "web.cmd"), []byte("@echo off\r\n\""+self+"\" web %*\r\n"), 0o755)
	// Claude Code runs its commands in Git Bash: the same command without an extension
	os.WriteFile(ai("web-bin", "web"), []byte("#!/bin/sh\nexec \""+strings.ReplaceAll(self, `\`, "/")+"\" web \"$@\"\n"), 0o755)
}
