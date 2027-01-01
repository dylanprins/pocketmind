package main

import (
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

func libName(f FileSrc) string { return strings.TrimSuffix(filepath.Base(f.Path), ".zim") }

// libFile: where an archive is on this computer ("" when it is not).
func libFile(f FileSrc) string {
	if p := libPath(f.Path); exists(p) {
		return p
	}
	return ""
}

func findLibrary(part string) *FileSrc {
	if part == "" { // every name contains "": that would pick the first archive
		return nil
	}
	for i := range libraries {
		if strings.Contains(libraries[i].Path, part) {
			return &libraries[i]
		}
	}
	return nil
}

// downloadLibrary fetches an archive as a job and makes the library server see it.
func downloadLibrary(f FileSrc) *Job {
	return runJob("library", "Downloading "+libName(f), f.Path, f.Bytes, func(j *Job) error {
		if err := fetchAll([]FileSrc{f}, libPath, j); err != nil {
			return err
		}
		refreshKiwix()
		return nil
	})
}

// removeLibrary deletes an archive from the drive. The library server is stopped first: on Windows
// a file it holds open cannot be deleted.
func removeLibrary(l FileSrc) error {
	was := kiwixState() == "ready"
	stopKiwix()
	err := os.Remove(libFile(l))
	os.Remove(runf("kiwix.sig")) // the list of archives is built again
	if was && len(zimFiles()) > 0 {
		startKiwix(nil)
	}
	return err
}

func zimFiles() []string {
	return globClean(data("knowledge", "zim", "*.zim"))
}

func kiwixState() string {
	if ourPid("kiwix") != 0 {
		return "ready"
	}
	return "off"
}

func stopKiwix() {
	if pid := ourPidNow("kiwix"); pid != 0 {
		killTree(pid)
	}
	os.Remove(runf("kiwix.pid"))
	os.Remove(runf("kiwix.stamp"))
}

var kiwixMu sync.Mutex // one start at a time: each may rebuild the list of archives

// startKiwix starts the library server. The list of archives is rebuilt only when the files changed.
func startKiwix(j *Job) error {
	kiwixMu.Lock()
	defer kiwixMu.Unlock()
	if j.cancelled() {
		return fmt.Errorf("cancelled")
	}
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
			if j.cancelled() {
				os.Remove(lib) // half a list must not pass for the whole one
				return fmt.Errorf("cancelled")
			}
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
	notePid("kiwix", pid)
	for i := 0; i < 40 && !portOpen(portKiwix) && pidAlive(pid) && !j.cancelled(); i++ {
		time.Sleep(250 * time.Millisecond)
	}
	if j.cancelled() {
		stopKiwix()
		return fmt.Errorf("cancelled")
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
