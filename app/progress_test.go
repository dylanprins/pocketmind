package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestPlainLine(t *testing.T) {
	for in, want := range map[string]string{
		"\x1b[32m✔\x1b[0m  Installing deps  ": "✔  Installing deps",
		"\x1b]0;title\x07done":                "done",
		"━━━━━━━━  ":                          "",
		"  ":                                  "",
		strings.Repeat("a", 500):              strings.Repeat("a", 160),
		strings.Repeat("é", 500):              strings.Repeat("é", 160),
	} {
		if got := plainLine(in); got != want {
			t.Errorf("plainLine(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRunLive(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	log := filepath.Join(t.TempDir(), "run.log")
	var got []string
	if _, err := runLive(log, nil, nil, func(l string) { got = append(got, l) }, "sh", "-c", `printf "one\rtwo\n"; echo three >&2`); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{"one", "two", "three"}) {
		t.Errorf("lines: %q", got)
	}
	b, _ := os.ReadFile(log)
	for _, l := range []string{"one", "two", "three"} {
		if !strings.Contains(string(b), l) {
			t.Errorf("%s is not in the log: %q", l, b)
		}
	}

	stop := make(chan struct{})
	time.AfterFunc(300*time.Millisecond, func() { close(stop) })
	began := time.Now()
	out, err := runLive(log, nil, stop, nil, "sh", "-c", "sleep 30 & echo $!; sleep 30")
	if err == nil || time.Since(began) > 5*time.Second {
		t.Errorf("stop: error %v after %s", err, time.Since(began))
	}
	child := atoiSafe(out)
	for i := 0; i < 20 && pidAlive(child); i++ { // the system clears an ended orphan away a moment later
		time.Sleep(100 * time.Millisecond)
	}
	if child == 0 || pidAlive(child) {
		t.Errorf("what the program started (%d) still runs", child)
	}

	got = nil
	out, err = runLive(log, nil, nil, func(l string) { got = append(got, l) }, "sh", "-c", `head -c 200000 /dev/zero | tr '\0' a; echo; echo end`)
	if err != nil || len(got) != 2 || len(got[0]) != 4096 || got[1] != "end" {
		t.Errorf("long line: %v, %d lines", err, len(got))
	}
	if len(out) != 64<<10 || !strings.HasSuffix(out, "a\nend\n") {
		t.Errorf("output not capped at its last 64 KB: %d", len(out))
	}

	// a program left running holds the output open: that must not keep the caller waiting
	began = time.Now()
	if _, err := runLive(log, nil, nil, nil, "sh", "-c", "sleep 8 & exit 0"); err != nil || time.Since(began) > 6*time.Second {
		t.Errorf("background program: %v after %s", err, time.Since(began))
	}
}

func TestRunningJob(t *testing.T) {
	hold := make(chan struct{})
	j := runJob("agent", "x", "hermes-chat", 0, func(*Job) error { <-hold; return nil })
	if runningJob("agent", "hermes-chat") != j {
		t.Error("the running job was not found")
	}
	if d := time.Now().UnixMilli() - j.Started; d < 0 || d > 1000 {
		t.Errorf("started %d ms ago", d)
	}
	if l := jobList(); l[len(l)-1].Started != j.Started {
		t.Error("the page does not get the start time")
	}
	if runningJob("agent", "other") != nil || runningJob("start", "hermes-chat") != nil {
		t.Error("found a job of another kind or target")
	}
	close(hold)
	for i := 0; i < 100 && runningJob("agent", "hermes-chat") != nil; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if runningJob("agent", "hermes-chat") != nil {
		t.Error("a finished job counts as running")
	}
}

func TestHermesContext(t *testing.T) {
	aiDir = t.TempDir()
	writeFile(runf("llama.ctx"), "16384")
	if err := hermesContext(); err == nil || !strings.Contains(err.Error(), "16384") {
		t.Errorf("16384: %v", err)
	}
	writeFile(runf("llama.ctx"), "65536")
	if err := hermesContext(); err != nil {
		t.Errorf("65536: %v", err)
	}
}

// A broken-off install may already have put the program in place; it must not count as installed.
func TestHermesHalfInstalled(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the made-up Hermes below is laid out as on Mac and Linux")
	}
	aiDir = t.TempDir()
	writeFile(hermesBin(), "")
	writeFile(hermesUnfinished(), "")
	if hermesInstalled() {
		t.Error("a half install counts as installed")
	}
	os.Remove(hermesUnfinished())
	if !hermesInstalled() {
		t.Error("a finished install does not count")
	}
}

func TestSoftwareProgress(t *testing.T) {
	file := bytes.Repeat([]byte("x"), 1000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(file))
	}))
	defer srv.Close()
	sum := sha256.Sum256(file)
	dataDir = t.TempDir()
	was := software
	t.Cleanup(func() { software = was })
	software = []Soft{{ID: "tool", OS: osName(), Path: "tool.zip", URL: srv.URL, Bytes: 1000, SHA: hex.EncodeToString(sum[:])}}
	writeFile(softPath("tool.zip")+".part", string(file[:400])) // an earlier download broke off here
	j := newJob("agent", "x", "x", 50)
	j.add(50)
	if _, err := ensureSoft("tool", "", j); err != nil {
		t.Fatal(err)
	}
	if j.TotalBytes != 1050 || j.DoneBytes != 1050 {
		t.Errorf("%d of %d bytes, want 1050 of 1050", j.DoneBytes, j.TotalBytes)
	}
	if _, err := ensureSoft("tool", "", j); err != nil || j.TotalBytes != 1050 {
		t.Errorf("a file that is there was counted again: %v, %d", err, j.TotalBytes)
	}
}

func TestLibraryCancel(t *testing.T) {
	aiDir, dataDir = t.TempDir(), t.TempDir()
	writeFile(kiwixBin(), "")
	writeFile(data("knowledge", "zim", "a.zim"), "x")
	j := newJob("service", "Starting the library", "library", 0)
	j.stop()
	if err := startKiwix(j); err == nil || err.Error() != "cancelled" {
		t.Errorf("startKiwix: %v", err)
	}
	if exists(runf("kiwix.sig")) {
		t.Error("a broken-off list counts as complete")
	}
	j.finish(nil)
}

func TestFollowed(t *testing.T) {
	ran := false
	if err := followed("Tool", func(j *Job) error { ran = j.Label == "Tool"; return nil }); err != nil || !ran {
		t.Errorf("followed: %v, ran %v", err, ran)
	}
	if err := followed("Tool", func(*Job) error { return os.ErrNotExist }); err == nil || err.Error() != os.ErrNotExist.Error() {
		t.Errorf("the reason was lost: %v", err)
	}
}

// fakeEngine writes down a running program as the model's engine.
func fakeEngine(t *testing.T) int {
	if runtime.GOOS == "windows" {
		t.Skip("uses sleep")
	}
	aiDir = t.TempDir()
	os.MkdirAll(ai("run"), 0o700)
	os.MkdirAll(ai("logs"), 0o700)
	pid, err := startDetached(logPath(), nil, aiDir, "sleep", "60")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { killTree(pid) })
	notePid("llama", pid)
	return pid
}

func cancelledJob() *Job {
	j := newJob("agent", "x", "x", 0)
	j.stop()
	return j
}

func TestCancelKeepsModel(t *testing.T) {
	pid := fakeEngine(t)
	if err := waitReady(cancelledJob(), time.Minute); err == nil || err.Error() != "cancelled" {
		t.Errorf("waitReady: %v", err)
	}
	writeFile(llamaBin(), "")
	writeFile(runf("llama.variant"), llamaVariant())
	if err := startLlama(&Model{Name: "m", MM: "-", MTP: "-"}, cancelledJob()); err == nil || err.Error() != "cancelled" {
		t.Errorf("startLlama: %v", err)
	}
	if ourPidNow("llama") != pid {
		t.Error("a cancelled job stopped the model that was running")
	}
}

func TestOneHermesInstaller(t *testing.T) {
	aiDir = t.TempDir()
	writeFile(hermesUnfinished(), fmt.Sprintf("%d %s", os.Getpid(), procStamp(os.Getpid())))
	if err := installHermes(nil); err == nil || err.Error() != "Hermes is already being installed" {
		t.Errorf("installHermes: %v", err)
	}
	if err := removeHermes(); err == nil || !exists(hermesUnfinished()) {
		t.Errorf("removed under a running installer: %v", err)
	}
	for _, gone := range []string{"", "999999999 long ago", fmt.Sprintf("%d another start", os.Getpid())} {
		writeFile(hermesUnfinished(), gone)
		if hermesInstalling() {
			t.Errorf("owner %q counts as alive", gone)
		}
	}
	writeFile(runf("llama.ctx"), "16384")
	if err := installHermes(nil); err == nil || !strings.Contains(err.Error(), "16384") {
		t.Errorf("a small context must be refused before the install: %v", err)
	}
}

func TestStopJobs(t *testing.T) {
	wait := func(j *Job) error { <-j.cancel; return nil }
	runJob("service", "x", "a", 0, wait)
	runJob("service", "x", "b", 0, wait)
	other := newJob("model", "x", "a", 0)
	if n := stopJobs("service"); n != 2 {
		t.Errorf("stopped %d jobs, want 2", n)
	}
	for i := 0; i < 100 && stopJobs("service") > 0; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if stopJobs("service") != 0 || other.cancelled() {
		t.Error("jobs still run, or one of another kind was stopped")
	}
	other.finish(nil)
}

// A cancelled start and a new one right after it: the second must write the whole list.
func TestLibraryListWhole(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	aiDir, dataDir = t.TempDir(), t.TempDir()
	script := func(p, s string) { writeFile(p, "#!/bin/sh\n"+s); os.Chmod(p, 0o755) }
	script(kiwixBin(), "exit 0\n")
	script(ai("bin", "kiwix-manage"), "sleep 0.3\necho \"$3\" >> \"$1\"\n")
	os.MkdirAll(ai("logs"), 0o700)
	for _, n := range []string{"a.zim", "b.zim", "c.zim"} {
		writeFile(data("knowledge", "zim", n), "x")
	}
	first := runJob("service", "x", "library", 0, startKiwix)
	time.Sleep(100 * time.Millisecond)
	second := runJob("service", "x", "library", 0, startKiwix)
	time.Sleep(650 * time.Millisecond) // both are halfway when they run side by side
	first.stop()
	for i := 0; i < 200 && runningJob("service", "library") != nil; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if b := readTrim(ai("kiwix-library.xml")); strings.Count(b, ".zim") != 3 {
		t.Errorf("the list is not whole:\n%s", b)
	}
	if !first.cancelled() || second.cancelled() || readInt(runf("kiwix.count"), 0) != 3 {
		t.Error("the second start did not finish the list")
	}
}

func TestOMLXCancel(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	aiDir, dataDir = t.TempDir(), t.TempDir()
	was := software
	t.Cleanup(func() { software = was })
	software = []Soft{{ID: "omlx-python", OS: osName(), Path: "py"}, {ID: "omlx", OS: osName(), Path: "whl"}}
	writeFile(softPath("py"), "")
	writeFile(softPath("whl"), "")
	os.MkdirAll(ai("logs"), 0o700)
	py := ai("omlx", "python", "bin", "python3")
	writeFile(py, "#!/bin/sh\nsleep 30\n")
	os.Chmod(py, 0o755)
	j := newJob("start", "x", "x", 0)
	time.AfterFunc(300*time.Millisecond, j.stop)
	began := time.Now()
	if err := installOMLX(j); err == nil || err.Error() != "cancelled" || time.Since(began) > 5*time.Second {
		t.Errorf("installOMLX: %v after %s", err, time.Since(began))
	}
}
