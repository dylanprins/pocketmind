package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Hermes Agent (Nous Research, hermesagent.com) is not part of Pocketmind and is never stored on the
// drive: Pocketmind runs Hermes's own official installer when it is first opened, into
// <home>/pocketmind/hermes, and points Hermes at the model that is running.

func hermesDir() string { return ai("hermes") }

func hermesBin() string {
	if runtime.GOOS != "windows" {
		return filepath.Join(hermesDir(), ".local", "bin", "hermes")
	}
	for _, c := range []string{`bin\hermes.cmd`, `bin\hermes.exe`, `hermes-agent\.venv\Scripts\hermes.exe`, `hermes-agent\venv\Scripts\hermes.exe`} {
		if p := filepath.Join(hermesDir(), c); exists(p) {
			return p
		}
	}
	found := ""
	filepath.Walk(hermesDir(), func(p string, st os.FileInfo, err error) error {
		if err == nil && found == "" && !st.IsDir() && (strings.EqualFold(st.Name(), "hermes.exe") || strings.EqualFold(st.Name(), "hermes.cmd")) {
			found = p
		}
		return nil
	})
	return found
}

// hermesUnfinished is a file that is there while the installer runs. It stays after a cancel, and when
// Pocketmind itself ended during the install: what is there then does not count as installed, and the
// next open runs the installer again. It goes when the installer ends by itself, also with an error.
// It holds the number and start time of the Pocketmind that installs, and is empty after a cancel.
func hermesUnfinished() string { return filepath.Join(hermesDir(), ".pocketmind-installing") }

// hermesInstalling: is a Pocketmind that still runs, this one or another, installing Hermes now?
func hermesInstalling() bool {
	pid, stamp, _ := strings.Cut(readTrim(hermesUnfinished()), " ")
	return sameProc(atoiSafe(pid), stamp)
}

func hermesInstalled() bool {
	if exists(hermesUnfinished()) { // asked first: looking for the program can take long on Windows
		return false
	}
	p := hermesBin()
	return p != "" && exists(p)
}

func hermesEnv() []string {
	env := setEnv(os.Environ(), "OPENAI_API_KEY", "local")
	if runtime.GOOS == "windows" {
		return setEnv(env, "HERMES_HOME", hermesDir())
	}
	return setEnv(env, "HOME", hermesDir(), "HERMES_HOME", filepath.Join(hermesDir(), ".hermes"))
}

// hermesHome: Hermes's own folder with its settings, chats and memory (and its installed parts).
func hermesHome() string {
	if runtime.GOOS == "windows" {
		return hermesDir()
	}
	return filepath.Join(hermesDir(), ".hermes")
}

// What a person builds up in Hermes: chats and sessions (state.db), memory, skills, its character,
// boards and schedules. A few megabytes. Not its settings (they name this computer's model) and
// not its installed parts.
var hermesKeep = []string{"state.db", "state.db-wal", "memories", "sessions", "skills", "SOUL.md", "kanban.db", "kanban.db-wal", "projects.db", "cron"}

// Hermes cannot keep its data on the drive itself: its installed parts live in the same folder and
// need a normal disk. So that data travels as a copy: hermesTake brings the newest set from the
// drive when Hermes starts here, hermesGive puts this computer's set on the drive when it stops.
// Whole sets, never a mix of two, so nothing shows up twice.

func hermesSet() string { return own("hermes") }

func copyItems(from, to string, names []string) {
	for _, n := range names {
		src, dst := filepath.Join(from, n), filepath.Join(to, n)
		os.RemoveAll(dst)
		if isDir(src) {
			copyTree(src, dst)
		} else if exists(src) {
			copyFile(src, dst, 0o600)
		}
	}
}

func hermesTake() {
	onDrive, here := readTrim(filepath.Join(hermesSet(), "given")), readTrim(filepath.Join(hermesHome(), ".pocketmind-given"))
	if ownDir == aiDir || onDrive == "" || onDrive <= here || hermesRunning() {
		return // nothing newer on the drive (or Hermes is at work: not now)
	}
	// what this computer had goes aside once, in case it was used without its set reaching the drive
	copyItems(hermesHome(), filepath.Join(hermesHome(), "backups", "before-drive-set"), hermesKeep)
	copyItems(hermesSet(), hermesHome(), hermesKeep)
	os.Remove(filepath.Join(hermesHome(), "state.db-shm"))
	os.Remove(filepath.Join(hermesHome(), "kanban.db-shm"))
	writeFile(filepath.Join(hermesHome(), ".pocketmind-given"), onDrive)
}

func hermesGive() {
	if ownDir == aiDir || !hermesInstalled() || !exists(filepath.Join(hermesHome(), "state.db")) {
		return
	}
	now := strconv.FormatInt(time.Now().Unix(), 10)
	copyItems(hermesHome(), hermesSet(), hermesKeep)
	writeFile(filepath.Join(hermesSet(), "given"), now)
	writeFile(filepath.Join(hermesHome(), ".pocketmind-given"), now)
}

func hx(args ...string) (string, error) {
	c := exec.Command(hermesBin(), args...)
	c.Env = hermesEnv()
	hideWindow(c)
	b, err := c.CombinedOutput()
	return string(b), err
}

func httpGetFile(url, dest string) error {
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", userAgent)
	r, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("the server answered %s", r.Status)
	}
	os.MkdirAll(filepath.Dir(dest), 0o755)
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, r.Body)
	return err
}

// installHermes runs Hermes's official installer, with its home folder redirected into the kit's own
// folder on this computer. No background service at login, no browser download.
func installHermes(j *Job) error {
	if hermesInstalled() {
		return nil
	}
	if err := hermesContext(); err != nil {
		return err
	}
	if hermesInstalling() {
		return fmt.Errorf("Hermes is already being installed")
	}
	os.MkdirAll(hermesDir(), 0o755)
	log := ai("logs", "hermes-install.log")
	var stop <-chan struct{}
	var show func(string)
	if j != nil {
		j.say("installing Hermes (about 6 GB, several minutes)")
		stop = j.cancel
		show = func(l string) { j.say("installing Hermes: " + l) }
	} else { // in a terminal: each line over the last, cut so it never wraps
		_, cols := ttySize()
		show = func(l string) { fmt.Printf("\r\033[K  %.*s", cols-3, l) }
		defer fmt.Print("\r\033[K")
	}
	line := func(l string) {
		if l = plainLine(l); l != "" {
			show(l)
		}
	}
	if err := writeFile(hermesUnfinished(), fmt.Sprintf("%d %s", os.Getpid(), procStamp(os.Getpid()))); err != nil {
		return err
	}
	defer func() {
		if exists(hermesUnfinished()) { // not finished: nobody is installing any more
			writeFile(hermesUnfinished(), "")
		}
	}()
	if runtime.GOOS == "windows" {
		ins := filepath.Join(hermesDir(), "install.ps1")
		if err := httpGetFile("https://hermesagent.com/install.ps1", ins); err != nil {
			return fmt.Errorf("could not reach hermesagent.com: %v", err)
		}
		runLive(log, hermesEnv(), stop, line, "powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", ins,
			"-HermesHome", hermesDir(), "-NonInteractive", "-IncludeDesktop", "-SkipBrowser", "-SkipComputerUse", "-NoGatewayService")
	} else {
		ins := filepath.Join(hermesDir(), "install.sh")
		if err := httpGetFile("https://hermesagent.com/install.sh", ins); err != nil {
			return fmt.Errorf("could not reach hermesagent.com: %v", err)
		}
		runLive(log, hermesEnv(), stop, line, "bash", ins, "--non-interactive", "--include-desktop", "--skip-browser", "--skip-computer-use", "--no-gateway-service")
	}
	if j.cancelled() {
		return fmt.Errorf("cancelled")
	}
	os.Remove(hermesUnfinished())
	if !hermesInstalled() {
		return fmt.Errorf("Hermes did not install (details: %s)", log)
	}
	return nil
}

// hermesContext refuses a running model whose context is too small: Hermes itself needs at least
// 64,000 tokens. It is asked before the install too, so nobody downloads 6 GB for nothing.
func hermesContext() error {
	if ctx := readInt(runf("llama.ctx"), 65536); ctx < 64000 {
		return fmt.Errorf("Hermes needs a context of at least 64,000 tokens; %s runs with %d. Use a bigger model (qwen4), or Pi for small models", readTrim(runf("llama.model")), ctx)
	}
	return nil
}

// hermesConfigure points Hermes at the running model.
func hermesConfigure() error {
	hermesTake()
	if err := hermesContext(); err != nil {
		return err
	}
	for _, kv := range [][2]string{{"model.default", apiModel()}, {"model.provider", "custom"},
		{"model.base_url", fmt.Sprintf("http://127.0.0.1:%d/v1", enginePort())}, {"model.context_length", strconv.Itoa(readInt(runf("llama.ctx"), 65536))}, {"updates.check", "false"}} {
		if o, err := hx("config", "set", kv[0], kv[1]); err != nil {
			return fmt.Errorf("could not write Hermes's settings: %s", lastLines(o, 2))
		}
	}
	return nil
}

var hermesLinkRe = regexp.MustCompile(`http://127\.0\.0\.1:\d+/webapp/launch#ticket=[A-Za-z0-9_-]+`)

// hermesChatLink starts Hermes's chat window service and returns a one-use sign-in link.
func hermesChatLink() (string, error) {
	if err := hermesConfigure(); err != nil {
		return "", err
	}
	o, _ := hx("webapp", "--no-open", "--port", strconv.Itoa(portHermes))
	l := hermesLinkRe.FindAllString(o, -1)
	if len(l) == 0 {
		return "", fmt.Errorf("Hermes did not start its chat window: %s", lastLines(o, 3))
	}
	return l[len(l)-1], nil
}

func hermesRunning() bool { return hermesInstalled() && portOpen(portHermes) }

// stopHermes stops Hermes's helper process; it only touches the copy Pocketmind installed.
func stopHermes() {
	defer hermesGive()
	if !hermesRunning() {
		return
	}
	hx("gateway", "stop")
	if runtime.GOOS == "darwin" {
		uid := strconv.Itoa(os.Getuid())
		for _, l := range strings.Split(out("launchctl", "list"), "\n") {
			f := strings.Fields(l)
			if len(f) == 3 && strings.HasPrefix(f[2], "com.nousresearch.hermes.runtime") &&
				strings.Contains(out("launchctl", "print", "gui/"+uid+"/"+f[2]), hermesDir()) {
				exec.Command("launchctl", "bootout", "gui/"+uid+"/"+f[2]).Run()
			}
		}
	}
}

func removeHermes() error {
	if hermesInstalling() {
		return fmt.Errorf("Hermes is being installed right now; wait until that is done")
	}
	stopHermes()
	return os.RemoveAll(hermesDir())
}

// runHermes: Hermes in this terminal.
func runHermes(wd string) error {
	if err := ensureReady(); err != nil {
		return err
	}
	if err := installHermes(nil); err != nil {
		return err
	}
	if err := hermesConfigure(); err != nil {
		return err
	}
	if wd == "" {
		wd = defaultWorkdir()
	}
	fmt.Printf("  Hermes · local model %s · /quit to come back\n", readTrim(runf("llama.model")))
	err := runInTerminal(wd, hermesEnv(), hermesBin())
	if !hermesRunning() {
		hermesGive()
	}
	return err
}
