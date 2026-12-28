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
	if !pidAlive(readInt(runf("llama.pid"), 0)) {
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
	if !pidAlive(readInt(runf("llama.pid"), 0)) {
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

func clearRunFiles() {
	for _, n := range []string{"llama.pid", "llama.model", "llama.ctx", "llama.port", "engine", "engine.kind", "omlx.ready", "chatpage"} {
		os.Remove(runf(n))
	}
}

func stopEngine() {
	pid := readInt(runf("llama.pid"), 0)
	port := enginePort()
	if pidAlive(pid) {
		killTree(pid)
	}
	for i := 0; i < 40 && portOpen(port); i++ {
		time.Sleep(250 * time.Millisecond)
	}
	clearRunFiles()
}

func logPath() string { return ai("logs", "llama-server.log") }

func tailLog(n int) string {
	b, _ := os.ReadFile(logPath())
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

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
			j.TotalBytes += sumBytes(m.missing())
		}
		if err := fetchAll(m.missing(), modelPath, j); err != nil {
			return nil, err
		}
	}
	var err error
	switch m.engine() {
	case "splash":
		err = startSplash(m, j)
	case "omlx":
		err = startOMLX(m, j)
	default:
		err = startLlama(m, j)
	}
	if err != nil {
		return nil, err
	}
	return m, nil
}

func startLlama(m *Model, j *Job) error {
	if err := installLlama(j); err != nil {
		return err
	}
	needLibgomp(j)
	stopEngine()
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
	case strings.HasPrefix(m.MTP, "dflash:"):
		if p := modelPath(m.MTP[7:]); exists(p) {
			args = append(args, "--spec-type", "draft-dflash", "--spec-draft-model", p)
		}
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
	writeFile(runf("llama.pid"), strconv.Itoa(pid))
	writeFile(runf("llama.model"), m.Name)
	writeFile(runf("llama.ctx"), strconv.Itoa(ctx))
	writeFile(runf("llama.port"), strconv.Itoa(portLlama))
	writeFile(runf("chatpage"), "")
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
		if err := unpack(a, ai("splash", "app"), 0); err != nil {
			return err
		}
		unquarantine(ai("splash"))
	}
	app := splashApp()
	if app == "" {
		return fmt.Errorf("Splash did not unpack as expected")
	}
	stopEngine()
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
	writeFile(runf("llama.pid"), strconv.Itoa(pid))
	writeFile(runf("llama.model"), m.Name)
	writeFile(runf("llama.ctx"), strconv.Itoa(ctx))
	writeFile(runf("llama.port"), strconv.Itoa(portSplash))
	writeFile(runf("engine"), id)
	writeFile(runf("engine.kind"), "splash")
	writeFile(runf("chatpage"), "")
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
	base := ai("omlx", "python", "bin", "python3")
	if o, err := runLogged(ai("logs", "setup.log"), nil, base, "-m", "venv", ai("omlx", "venv")); err != nil {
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
	if o, err := runLogged(ai("logs", "setup.log"), nil, vpy, args...); err != nil {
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
	stopEngine()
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
	writeFile(runf("llama.pid"), strconv.Itoa(pid))
	writeFile(runf("llama.model"), m.Name)
	writeFile(runf("llama.ctx"), "65536")
	writeFile(runf("llama.port"), strconv.Itoa(portOMLX))
	writeFile(runf("engine"), id)
	writeFile(runf("engine.kind"), "omlx")
	os.Remove(runf("omlx.ready"))
	os.Remove(runf("chatpage"))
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

// waitReady waits until the model answers. It returns an error with the end of the log when the engine stopped.
func waitReady(j *Job, max time.Duration) error {
	end := time.Now().Add(max)
	for time.Now().Before(end) {
		if j != nil && j.cancelled() {
			stopEngine()
			return fmt.Errorf("cancelled")
		}
		switch modelState() {
		case "ready":
			go measureSpeed()
			return nil
		case "off":
			log := lastLines(tailLog(12), 6)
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
