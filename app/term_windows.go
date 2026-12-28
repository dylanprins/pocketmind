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
	// The line is written out here: `start` takes its first quoted word as the window title, and Go
	// would not put quotes around words without spaces.
	line := `cmd /c start "Pocketmind" /D ` + winQuote(dir)
	for _, a := range args {
		line += " " + winQuote(a)
	}
	c := exec.Command("cmd")
	hideWindow(c)
	c.SysProcAttr.CmdLine = line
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

// winQuote puts a word in quotes for cmd (a path may hold spaces or &).
func winQuote(s string) string {
	s = strings.ReplaceAll(s, `"`, ``)
	if strings.HasSuffix(s, `\`) { // a backslash before the closing quote would swallow it; "E:\." is still E:\
		s += "."
	}
	return `"` + s + `"`
}

func writeWebWrapper(self string) {
	os.MkdirAll(ai("web-bin"), 0o755)
	os.WriteFile(ai("web-bin", "web.cmd"), []byte("@echo off\r\n\""+self+"\" web %*\r\n"), 0o755)
	// Claude Code runs its commands in Git Bash: the same command without an extension
	os.WriteFile(ai("web-bin", "web"), []byte("#!/bin/sh\nexec \""+strings.ReplaceAll(self, `\`, "/")+"\" web \"$@\"\n"), 0o755)
}
