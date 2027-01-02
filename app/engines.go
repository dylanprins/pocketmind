package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

func runf(n string) string { return ai("run", n) }

func portOpen(port int) bool {
	c, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), 400*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

func httpOK(port int, path string) bool {
	c := http.Client{Timeout: 3 * time.Second}
	r, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d%s", port, path))
	if err != nil {
		return false
	}
	r.Body.Close()
	return r.StatusCode == 200
}

// enginePort is the port of the engine that is running (llama.cpp's when none is).
func enginePort() int { return readInt(runf("llama.port"), portLlama) }

func runningModel() *Model {
	if ourPid("llama") == 0 {
		return nil
	}
	return findModel(readTrim(runf("llama.model")))
}

// apiModel is the name the running server knows the model by.
func apiModel() string {
	if s := readTrim(runf("engine")); s != "" {
		return s
	}
	return readTrim(runf("llama.model"))
}

// modelState: off | loading | ready
func modelState() string {
	if ourPid("llama") == 0 {
		return "off"
	}
	if exists(runf("engine")) { // Splash and oMLX: ready is recorded once they answered
		if exists(runf("omlx.ready")) {
			return "ready"
		}
		if httpOK(enginePort(), "/health") && readTrim(runf("engine.kind")) == "splash" {
			writeFile(runf("omlx.ready"), "")
			return "ready"
		}
		return "loading"
	}
	if httpOK(enginePort(), "/health") {
		return "ready"
	}
	return "loading"
}

// notePid writes down a process Pocketmind started: its number and when it started. The number
// alone is not enough: after a restart of the computer, or simply later, another program can have it,
// and that program must never be taken for ours (or stopped).
func notePid(name string, pid int) {
	writeFile(runf(name+".pid"), strconv.Itoa(pid))
	writeFile(runf(name+".stamp"), procStamp(pid))
}

// sameProc: is the process with this number still the one that started at stamp?
func sameProc(pid int, stamp string) bool {
	return pidAlive(pid) && procStamp(pid) == stamp
}

// ourPidNow gives the number of the process written down under name when it is still that same
// process, else 0. This is the full check; everything that stops a process uses it.
func ourPidNow(name string) int {
	pid := readInt(runf(name+".pid"), 0)
	if !sameProc(pid, readTrim(runf(name+".stamp"))) {
		return 0
	}
	return pid
}

var (
	seenMu sync.Mutex
	seen   = map[string]struct { // the last positive verdict of ourPidNow, per name
		pid int
		at  time.Time
	}{}
)

// ourPid is ourPidNow for showing things: the page asks several times a second, and on a Mac the
// full check starts a program each time. A positive answer is reused for two seconds, as long as
// the same number is written down and that process is alive.
func ourPid(name string) int {
	pid := readInt(runf(name+".pid"), 0)
	seenMu.Lock()
	last := seen[name]
	seenMu.Unlock()
	if pid != 0 && pid == last.pid && time.Since(last.at) < 2*time.Second && pidAlive(pid) {
		return pid
	}
	pid = ourPidNow(name)
	seenMu.Lock()
	seen[name] = struct {
		pid int
		at  time.Time
	}{pid, time.Now()}
	seenMu.Unlock()
	return pid
}

func clearRunFiles() {
	for _, n := range []string{"llama.pid", "llama.stamp", "llama.model", "llama.ctx", "llama.port", "engine", "engine.kind", "omlx.ready"} {
		os.Remove(runf(n))
	}
}

// engineMu: one start or stop of an engine at a time (two at once would leave an engine running
// that the run files no longer name).
var engineMu sync.Mutex

func stopEngine() {
	engineMu.Lock()
	defer engineMu.Unlock()
	stopEngineNow()
}

// stopEngineNow is stopEngine for callers that hold engineMu.
func stopEngineNow() {
	pid := ourPidNow("llama")
	port := enginePort()
	if pid != 0 {
		killTree(pid)
	}
	for i := 0; i < 40 && portOpen(port); i++ {
		time.Sleep(250 * time.Millisecond)
	}
	clearRunFiles()
}

func logPath() string { return ai("logs", "llama-server.log") }

// startModel starts a model (a family name or a row name) and returns once the engine process
// is started; waitReady waits until it answers.
func startModel(name string, j *Job) (*Model, error) {
	m := resolve(name)
	if m == nil {
		return nil, fmt.Errorf("unknown model %q", name)
	}
	switch m.fit() {
	case "big":
		return nil, fmt.Errorf("%s does not fit on this computer (it needs %d GB, about %d GB is available)", m.Fam, m.MemGB, detectMachine().BudgetGB)
	case "missing":
		return nil, fmt.Errorf("%s is not on the drive and there is no download address for it", m.Name)
	}
	if !m.have() {
		if j != nil {
			atomic.AddInt64(&j.TotalBytes, sumBytes(m.missing()))
		}
		if err := fetchAll(m.missing(), modelPath, j); err != nil {
			return nil, err
		}
	}
	if err := startEngine(m, j); err != nil {
		return nil, err
	}
	return m, nil
}

// startEngine starts the engine that runs m. It is the only way in to the three starters below,
// which stop the engine that runs now and write the run files: one at a time.
func startEngine(m *Model, j *Job) error {
	engineMu.Lock()
	defer engineMu.Unlock()
	switch m.engine() {
	case "splash":
		return startSplash(m, j)
	case "omlx":
		return startOMLX(m, j)
	}
	return startLlama(m, j)
}

func startLlama(m *Model, j *Job) error {
	if err := installLlama(j); err != nil {
		return err
	}
	needLibgomp(j)
	if j.cancelled() { // before the model that runs now is stopped
		return fmt.Errorf("cancelled")
	}
	stopEngineNow()
	if portOpen(portLlama) {
		return fmt.Errorf("port %d is in use by another program (maybe an AI server started outside Pocketmind); close it and try again", portLlama)
	}
	ctx := m.ctx()
	if forceCtx > 0 {
		ctx = forceCtx
	}
	args := []string{"-m", m.mainFile(), "--alias", m.Name, "--host", "127.0.0.1", "--port", strconv.Itoa(portLlama), "-c", strconv.Itoa(ctx), "-np", "1", "--jinja"}
	if m.MM != "-" && exists(modelPath(m.MM)) {
		args = append(args, "--mmproj", modelPath(m.MM))
	}
	switch {
	case m.MTP == "builtin": // the speed-up is inside the model file itself
		args = append(args, "--spec-type", "draft-mtp", "--spec-draft-n-max", "2")
	case m.MTP != "-" && !strings.HasPrefix(m.MTP, "splash:"):
		if p := modelPath(m.MTP); exists(p) {
			args = append(args, "--spec-type", "draft-mtp", "--spec-draft-model", p)
		}
	}
	if t := kit("catalog", "templates", m.Name+".jinja"); exists(t) {
		args = append(args, "--chat-template-file", t)
	}
	if extra := strings.Fields(os.Getenv("LLAMA_ARGS")); len(extra) > 0 {
		args = append(args, extra...)
	}
	args = append(args, extraArgs...)
	env := os.Environ()
	if runtime.GOOS == "linux" {
		env = append(env, "LD_LIBRARY_PATH="+ai("bin")+":"+os.Getenv("LD_LIBRARY_PATH"))
	}
	if j != nil {
		j.say("loading " + m.Name)
	}
	pid, err := startDetached(logPath(), env, ai("bin"), llamaBin(), args...)
	if err != nil {
		return err
	}
	notePid("llama", pid)
	writeFile(runf("llama.model"), m.Name)
	writeFile(runf("llama.ctx"), strconv.Itoa(ctx))
	writeFile(runf("llama.port"), strconv.Itoa(portLlama))
	return nil
}

// ---- Splash (Mac, M3 or newer, macOS 26.4+) ----

func splashApp() string {
	es, _ := filepath.Glob(ai("splash", "app", "splash-*"))
	for _, e := range es {
		if exists(filepath.Join(e, "python", "bin", "python3")) {
			return e
		}
	}
	return ""
}

func startSplash(m *Model, j *Job) error {
	if !splashSupported() {
		return fmt.Errorf("Splash needs a Mac with an M3 or newer and macOS 26.4 or newer")
	}
	draft := modelPath(strings.TrimPrefix(m.MTP, "splash:"))
	if !isDir(draft) {
		return fmt.Errorf("the draft model for Splash is missing: %s", draft)
	}
	if splashApp() == "" {
		a, err := ensureSoft("splash", "", j)
		if err != nil {
			return err
		}
		if j != nil {
			j.say("unpacking Splash")
		}
		if err := unpackWhole(a, ai("splash", "app"), 0); err != nil {
			return err
		}
		unquarantine(ai("splash"))
	}
	app := splashApp()
	if app == "" {
		return fmt.Errorf("Splash did not unpack as expected")
	}
	if j.cancelled() { // before the model that runs now is stopped
		return fmt.Errorf("cancelled")
	}
	stopEngineNow()
	if portOpen(portSplash) {
		return fmt.Errorf("port %d is in use by another program; close it and try again", portSplash)
	}
	ctx := m.ctx()
	id := "local/" + m.Name
	args := []string{"-m", "install.launcher", "serve", "--offline", "--model", id, "--model-dir", m.mainFile(),
		"--draft-model", draft, "--max-context", strconv.Itoa(ctx/1024) + "K", "--port", strconv.Itoa(portSplash)}
	// Splash reads pictures only with a BF16, F16 or F32 vision file
	if mm := m.MM; mm != "-" && (strings.Contains(mm, "BF16") || strings.Contains(mm, "F16") || strings.Contains(mm, "F32")) && exists(modelPath(mm)) {
		args = append(args, "--mmproj", modelPath(mm))
	}
	os.MkdirAll(ai("splash", "home"), 0o755)
	env := []string{"HOME=" + ai("splash", "home"), "PYTHONPATH=" + app, "PATH=" + os.Getenv("PATH"), "TMPDIR=" + os.Getenv("TMPDIR")}
	if j != nil {
		j.say("loading " + m.Name + " on Splash")
	}
	pid, err := startDetached(logPath(), env, app, filepath.Join(app, "python", "bin", "python3"), args...)
	if err != nil {
		return err
	}
	notePid("llama", pid)
	writeFile(runf("llama.model"), m.Name)
	writeFile(runf("llama.ctx"), strconv.Itoa(ctx))
	writeFile(runf("llama.port"), strconv.Itoa(portSplash))
	writeFile(runf("engine"), id)
	writeFile(runf("engine.kind"), "splash")
	os.Remove(runf("omlx.ready"))
	return nil
}

// ---- oMLX (Apple Silicon Macs, macOS 15+): the backup fast engine ----

func omlxBin() string { return ai("omlx", "venv", "bin", "omlx") }

func installOMLX(j *Job) error {
	if exists(omlxBin()) {
		return nil
	}
	py, err := ensureSoft("omlx-python", "", j)
	if err != nil {
		return err
	}
	wheel, err := ensureSoft("omlx", "", j)
	if err != nil {
		return err
	}
	if j != nil {
		j.say("installing oMLX (a minute or two)")
	}
	if !exists(ai("omlx", "python", "bin", "python3")) {
		if err := unpack(py, ai("omlx"), 0); err != nil {
			return err
		}
	}
	var stop <-chan struct{}
	if j != nil {
		stop = j.cancel
	}
	base := ai("omlx", "python", "bin", "python3")
	if o, err := runLive(ai("logs", "setup.log"), nil, stop, nil, base, "-m", "venv", ai("omlx", "venv")); j.cancelled() {
		return fmt.Errorf("cancelled")
	} else if err != nil {
		return fmt.Errorf("could not prepare Python for oMLX: %s", o)
	}
	vpy := ai("omlx", "venv", "bin", "python")
	// When the drive carries oMLX's packages (kit/python/wheels-mac-omlx) they are used and nothing is
	// fetched; otherwise pip downloads what oMLX needs.
	wheels := kit("python", "wheels-mac-omlx")
	var args []string
	if es, _ := filepath.Glob(filepath.Join(wheels, "*.whl")); len(es) > 20 {
		names := map[string]bool{}
		for _, e := range es {
			if i := strings.Index(filepath.Base(e), "-"); i > 0 {
				names[filepath.Base(e)[:i]] = true
			}
		}
		args = append([]string{"-m", "pip", "install", "-q", "--no-index", "--no-deps", "--pre", "--find-links", wheels}, sortedKeys(names)...)
	} else {
		args = []string{"-m", "pip", "install", "-q", wheel}
	}
	if o, err := runLive(ai("logs", "setup.log"), nil, stop, nil, vpy, args...); j.cancelled() || err != nil {
		os.Remove(omlxBin()) // half an install must not count as installed
		if j.cancelled() {
			return fmt.Errorf("cancelled")
		}
		return fmt.Errorf("could not install oMLX: %s", lastLines(o, 3))
	}
	if !exists(omlxBin()) {
		return fmt.Errorf("oMLX did not install as expected")
	}
	return nil
}

func startOMLX(m *Model, j *Job) error {
	if !omlxSupported() {
		return fmt.Errorf("oMLX needs an Apple Silicon Mac with macOS 15 or newer")
	}
	if err := installOMLX(j); err != nil {
		return err
	}
	if j.cancelled() { // before the model that runs now is stopped
		return fmt.Errorf("cancelled")
	}
	stopEngineNow()
	if portOpen(portOMLX) {
		return fmt.Errorf("port %d is in use by another program; close it and try again", portOMLX)
	}
	dir := m.mainFile()
	id := filepath.Base(dir)
	ram := detectMachine().RAMGB
	home := ai("omlx", "home")
	os.MkdirAll(filepath.Join(home, ".omlx"), 0o755)
	os.MkdirAll(filepath.Join(home, "hf"), 0o755)
	trust := false
	if es, _ := filepath.Glob(filepath.Join(dir, "*.py")); len(es) > 0 {
		trust = true // the model ships its maker's own text-handling code
	}
	writeFile(filepath.Join(home, ".omlx", "model_settings.json"),
		fmt.Sprintf(`{ "version": 4, "models": { %q: { "qwen4_ple_ssd_offload": %v, "trust_remote_code": %v, "mtp_enabled": true } } }`+"\n", id, ram < 48, trust))
	args := []string{"serve", "--model-dir", filepath.Dir(dir), "--port", strconv.Itoa(portOMLX), "--headless"}
	if ram <= 36 { // its memory guard refuses Qwen4 on a 32 GB Mac
		args = append(args, "--memory-guard", "off")
	}
	env := []string{"HOME=" + home, "HF_HOME=" + filepath.Join(home, "hf"), "HF_HUB_OFFLINE=1", "PATH=" + os.Getenv("PATH"), "TMPDIR=" + os.Getenv("TMPDIR")}
	if j != nil {
		j.say("loading " + m.Name + " on oMLX")
	}
	pid, err := startDetached(logPath(), env, ai("omlx"), omlxBin(), args...)
	if err != nil {
		return err
	}
	notePid("llama", pid)
	writeFile(runf("llama.model"), m.Name)
	writeFile(runf("llama.ctx"), "65536")
	writeFile(runf("llama.port"), strconv.Itoa(portOMLX))
	writeFile(runf("engine"), id)
	writeFile(runf("engine.kind"), "omlx")
	os.Remove(runf("omlx.ready"))
	// oMLX loads the model on its first request: send one, and mark it ready when it answered
	go func() {
		for i := 0; i < 180 && !httpOK(portOMLX, "/health"); i++ {
			time.Sleep(time.Second)
		}
		if _, err := chatOnce(portOMLX, id, "Say only: ok", 16, 600*time.Second); err == nil {
			writeFile(runf("omlx.ready"), "")
		} else {
			killTree(pid)
		}
	}()
	return nil
}

// waitReady waits until the model answers. It returns an error with the end of the log when the engine
// stopped. A cancel ends only the wait: the caller stops the engine when it started it itself.
func waitReady(j *Job, max time.Duration) error {
	end := time.Now().Add(max)
	for time.Now().Before(end) {
		if j.cancelled() {
			return fmt.Errorf("cancelled")
		}
		switch modelState() {
		case "ready":
			go measureSpeed()
			return nil
		case "off":
			log := lastLines(readTrim(logPath()), 6)
			clearRunFiles()
			return fmt.Errorf("the model stopped while loading. Usually this means not enough memory: close other apps or pick a smaller model.\n%s", log)
		}
		time.Sleep(time.Second)
	}
	return fmt.Errorf("the model did not become ready in time")
}

// chatOnce sends one question and returns the answer text and how many tokens it took.
func chatOnce(port int, model, prompt string, maxTokens int, timeout time.Duration) (struct {
	Text   string
	Tokens int
}, error) {
	var res struct {
		Text   string
		Tokens int
	}
	body, _ := json.Marshal(map[string]any{"model": model, "max_tokens": maxTokens, "temperature": 0,
		"messages": []map[string]string{{"role": "user", "content": prompt}}})
	c := http.Client{Timeout: timeout}
	r, err := c.Post(fmt.Sprintf("http://127.0.0.1:%d/v1/chat/completions", port), "application/json", bytes.NewReader(body))
	if err != nil {
		return res, err
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	var v struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if json.Unmarshal(b, &v) != nil || len(v.Choices) == 0 {
		return res, fmt.Errorf("the engine gave no answer")
	}
	res.Text, res.Tokens = v.Choices[0].Message.Content, v.Usage.CompletionTokens
	return res, nil
}

// measureSpeed: once per model per computer, a short writing test right after the model is ready.
func measureSpeed() {
	m := runningModel()
	if m == nil || speedHere(m.Name) != "" {
		return
	}
	t0 := time.Now()
	r, err := chatOnce(enginePort(), apiModel(), "Write one paragraph about why clean drinking water matters.", 200, 120*time.Second)
	if sec := time.Since(t0).Seconds(); err == nil && r.Tokens > 20 && sec > 0.5 {
		writeFile(ai("speed", m.Name), strconv.Itoa(int(float64(r.Tokens)/sec+0.5)))
	}
}

func lastLines(s string, n int) string {
	l := strings.Split(strings.TrimSpace(s), "\n")
	if len(l) > n {
		l = l[len(l)-n:]
	}
	return strings.Join(l, "\n")
}
