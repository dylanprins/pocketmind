package main

import (
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func libName(f FileSrc) string { return strings.TrimSuffix(filepath.Base(f.Path), ".zim") }

// libFile: where an archive is on this computer ("" when it is not). The map archives of the old
// kit layout live in maps/kiwix-maps.
func libFile(f FileSrc) string {
	if p := libPath(f.Path); exists(p) {
		return p
	}
	if p := kit("maps", "kiwix-maps", filepath.Base(f.Path)); exists(p) {
		return p
	}
	return ""
}

func findLibrary(part string) *FileSrc {
	for i := range libraries {
		if libraries[i].Path == part || strings.Contains(libraries[i].Path, part) {
			return &libraries[i]
		}
	}
	return nil
}

func zimFiles() []string {
	return append(globClean(data("knowledge", "zim", "*.zim")), globClean(kit("maps", "kiwix-maps", "*.zim"))...)
}

func kiwixState() string {
	if pidAlive(readInt(runf("kiwix.pid"), 0)) {
		return "ready"
	}
	return "off"
}

func stopKiwix() {
	if pid := readInt(runf("kiwix.pid"), 0); pidAlive(pid) {
		killTree(pid)
	}
	os.Remove(runf("kiwix.pid"))
}

// startKiwix starts the library server. The list of archives is rebuilt only when the files changed.
func startKiwix(j *Job) error {
	if kiwixState() == "ready" {
		return nil
	}
	if err := installKiwix(j); err != nil {
		return err
	}
	zims := zimFiles()
	if len(zims) == 0 {
		return fmt.Errorf("there are no library archives on the drive yet; download one first")
	}
	lib := ai("kiwix-library.xml")
	var sig strings.Builder
	for _, z := range zims {
		if st, err := os.Stat(z); err == nil {
			fmt.Fprintf(&sig, "%d %s\n", st.Size(), z)
		}
	}
	want := strconv.FormatUint(uint64(crc32.ChecksumIEEE([]byte(sig.String()))), 10)
	if !exists(lib) || readTrim(runf("kiwix.sig")) != want {
		os.Remove(lib)
		n := 0
		manage := ai("bin", exeName("kiwix-manage"))
		for _, z := range zims {
			if j != nil {
				j.say(fmt.Sprintf("indexing the library: %d of %d archives", n+1, len(zims)))
			}
			if _, err := runLogged(ai("logs", "kiwix-serve.log"), nil, manage, lib, "add", z); err == nil {
				n++
			}
		}
		writeFile(runf("kiwix.count"), strconv.Itoa(n))
		writeFile(runf("kiwix.sig"), want)
	}
	if !exists(lib) {
		return fmt.Errorf("the library list could not be built (details: %s)", ai("logs", "kiwix-serve.log"))
	}
	pid, err := startDetached(ai("logs", "kiwix-serve.log"), nil, ai("bin"), kiwixBin(), "--port", strconv.Itoa(portKiwix), "--address", "127.0.0.1", "--library", lib)
	if err != nil {
		return err
	}
	writeFile(runf("kiwix.pid"), strconv.Itoa(pid))
	for i := 0; i < 40 && !portOpen(portKiwix); i++ {
		time.Sleep(250 * time.Millisecond)
	}
	if !pidAlive(pid) {
		return fmt.Errorf("the library server did not start (details: %s)", ai("logs", "kiwix-serve.log"))
	}
	return nil
}

func refreshKiwix() {
	os.Remove(runf("kiwix.sig"))
	if kiwixState() == "ready" {
		stopKiwix()
		startKiwix(nil)
	}
}

func isOffline() bool { return readTrim(ai("online")) == "off" }

func setOffline(on bool) {
	if on {
		writeFile(ai("online"), "off")
	} else {
		writeFile(ai("online"), "on")
		stopKiwix()
	}
}

// stopAll stops everything the program started.
func stopAll() {
	stopHermes()
	stopEngine()
	stopKiwix()
}
