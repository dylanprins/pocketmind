//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

func openBrowser(url string) {
	if runtime.GOOS == "darwin" {
		exec.Command("open", url).Start()
		return
	}
	if _, err := exec.LookPath("xdg-open"); err == nil {
		exec.Command("xdg-open", url).Start()
	}
}

func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// openTerminal opens a new terminal window that runs the given program.
func openTerminal(dir string, args ...string) error {
	var q []string
	for _, a := range args {
		q = append(q, shQuote(a))
	}
	line := "cd " + shQuote(dir) + " && " + strings.Join(q, " ")
	if runtime.GOOS == "darwin" {
		script := fmt.Sprintf(`tell application "Terminal"
activate
do script %q
end tell`, line)
		return exec.Command("osascript", "-e", script).Run()
	}
	for _, t := range [][]string{{"x-terminal-emulator", "-e"}, {"gnome-terminal", "--"}, {"konsole", "-e"}, {"xfce4-terminal", "-e"}, {"xterm", "-e"}} {
		if _, err := exec.LookPath(t[0]); err == nil {
			a := append(t[1:], "sh", "-c", line)
			return exec.Command(t[0], a...).Start()
		}
	}
	return fmt.Errorf("no terminal program was found; run this yourself: %s", line)
}

// pickFolder opens the folder window of the system and returns the chosen folder ("" when none).
func pickFolder(prompt string) string {
	var f string
	switch {
	case runtime.GOOS == "darwin":
		f = out("osascript", "-e", fmt.Sprintf(`POSIX path of (choose folder with prompt %q)`, prompt))
	case os.Getenv("DISPLAY")+os.Getenv("WAYLAND_DISPLAY") == "":
		return ""
	default:
		if _, err := exec.LookPath("zenity"); err == nil {
			f = out("zenity", "--file-selection", "--directory", "--title="+prompt)
		} else if _, err := exec.LookPath("kdialog"); err == nil {
			f = out("kdialog", "--getexistingdirectory", os.Getenv("HOME"), "--title", prompt)
		}
	}
	f = strings.TrimRight(strings.TrimSpace(f), "/")
	if f != "" && isDir(f) {
		return f
	}
	return ""
}

func shellScriptExt() string { return "" }

// writeWebWrapper puts a `web` command on the agents' PATH that calls this program's web tool.
func writeWebWrapper(self string) {
	os.MkdirAll(ai("web-bin"), 0o755)
	os.WriteFile(ai("web-bin", "web"), []byte("#!/bin/sh\nexec "+shQuote(self)+" web \"$@\"\n"), 0o755)
}
