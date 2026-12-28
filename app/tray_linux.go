//go:build linux

package main

import (
	"os"
	"os/exec"
	"strconv"
)

// The tray icon on Linux. There is no one way that works on every desktop; this uses the
// "app indicator" that Ubuntu, KDE and many others show, through the system's own Python. When the
// desktop has no such thing, nothing is shown and Pocketmind works as before (quit from its page).
const trayPy = `import os, sys, subprocess
try:
    import gi
    gi.require_version("Gtk", "3.0")
    try:
        gi.require_version("AyatanaAppIndicator3", "0.1")
        from gi.repository import AyatanaAppIndicator3 as AI
    except Exception:
        gi.require_version("AppIndicator3", "0.1")
        from gi.repository import AppIndicator3 as AI
    from gi.repository import Gtk, GLib
except Exception:
    sys.exit(0)
prog, icon, pid = sys.argv[1], sys.argv[2], int(sys.argv[3])
ind = AI.Indicator.new("pocketmind", icon, AI.IndicatorCategory.APPLICATION_STATUS)
ind.set_status(AI.IndicatorStatus.ACTIVE)
ind.set_title("Pocketmind")
menu = Gtk.Menu()
def add(label, words, leave=False):
    it = Gtk.MenuItem(label=label)
    def go(_):
        subprocess.Popen([prog] + words)
        if leave:
            Gtk.main_quit()
    it.connect("activate", go)
    menu.append(it)
stats = Gtk.MenuItem(label="Pocketmind")
stats.set_sensitive(False)
menu.append(stats)
menu.append(Gtk.SeparatorMenuItem())
def refresh():
    try:
        out = subprocess.run([prog, "stats"], capture_output=True, text=True, timeout=5).stdout.strip()
        if out:
            stats.set_label(out)
    except Exception:
        pass
    return True
refresh()
GLib.timeout_add_seconds(3, refresh)
add("Open Pocketmind", ["app"])
menu.append(Gtk.SeparatorMenuItem())
add("Quit", ["quit"], True)
add("Quit and stop the model", ["quit", "--stop"], True)
menu.show_all()
ind.set_menu(menu)
def alive():
    try:
        os.kill(pid, 0)
        return True
    except OSError:
        Gtk.main_quit()
        return False
GLib.timeout_add_seconds(2, alive)
Gtk.main()
`

var trayCmd *exec.Cmd

func startTray(url string) {
	py, err := exec.LookPath("python3")
	if err != nil || (os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "") {
		return
	}
	script := runf("tray.py")
	if writeFile(script, trayPy) != nil {
		return
	}
	trayCmd = exec.Command(py, script, cliPath(), kit("assets", "pocketmind-icon-256.png"), strconv.Itoa(os.Getpid()))
	if trayCmd.Start() != nil {
		trayCmd = nil
		return
	}
	go trayCmd.Wait()
}

func stopTray() {
	if trayCmd != nil && trayCmd.Process != nil {
		trayCmd.Process.Kill()
	}
}
