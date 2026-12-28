package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Live figures for the page and the menu bar / tray icon: which model is loaded, how full its
// context is, how fast it answers, and how busy the computer is.

type chatUse struct {
	sync.Mutex
	Prompt, Completion int       // tokens of the last answer the page's chat got
	Speed              float64   // tokens per second while it was written
	When               time.Time // when that answer ended
	Model              string    // the model it came from (a new model starts empty)
	Busy               int       // answers being written right now
	Total              int64     // tokens written since the program started
}

var lastUse chatUse

// noteUse records what one request to the engine used. Called by the chat (chat.go).
func noteUse(prompt, completion int, writing time.Duration) {
	lastUse.Lock()
	defer lastUse.Unlock()
	lastUse.Prompt, lastUse.Completion, lastUse.When, lastUse.Model = prompt, completion, time.Now(), readTrim(runf("llama.model"))
	lastUse.Total += int64(completion)
	if writing > 200*time.Millisecond && completion > 1 {
		lastUse.Speed = float64(completion) / writing.Seconds()
	}
}

func busy(delta int) {
	lastUse.Lock()
	lastUse.Busy += delta
	lastUse.Unlock()
}

// quiet runs a small system command and returns what it printed ("" when it is not there).
func quiet(name string, args ...string) string {
	c := exec.Command(name, args...)
	hideWindow(c)
	b, err := c.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// nvidiaLoad: load and memory of the first NVIDIA card (ok false when there is none).
func nvidiaLoad() (percent int, usedGB, totalGB float64, ok bool) {
	if _, err := exec.LookPath("nvidia-smi"); err != nil {
		return
	}
	line := strings.Split(quiet("nvidia-smi", "--query-gpu=utilization.gpu,memory.used,memory.total", "--format=csv,noheader,nounits"), "\n")[0]
	f := strings.Split(line, ",")
	if len(f) != 3 {
		return
	}
	p, e1 := strconv.Atoi(strings.TrimSpace(f[0]))
	u, e2 := strconv.ParseFloat(strings.TrimSpace(f[1]), 64)
	t, e3 := strconv.ParseFloat(strings.TrimSpace(f[2]), 64)
	if e1 != nil || e2 != nil || e3 != nil {
		return
	}
	return p, round1(u / 1024), round1(t / 1024), true
}

// splashMemoryGB: what the Splash engine says it holds (more exact than the system's figure).
func splashMemoryGB(port int) float64 {
	c := http.Client{Timeout: 800 * time.Millisecond}
	r, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/status", port))
	if err != nil {
		return 0
	}
	defer r.Body.Close()
	var s struct {
		Actual struct {
			Current float64 `json:"current_bytes"`
		} `json:"memory_actual"`
	}
	b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	json.Unmarshal(b, &s)
	return s.Actual.Current / 1e9
}

var (
	statsMu   sync.Mutex
	statsAt   time.Time
	statsLast map[string]any
)

// A short history for the graphs: one sample every 3 seconds, the last 2 minutes.
const histLen = 40

var (
	histMu                                 sync.Mutex
	histCPU, histGPU, histMem, histContext []float64
	histOnce                               sync.Once
)

func push(a []float64, v float64) []float64 {
	a = append(a, v)
	if len(a) > histLen {
		a = a[len(a)-histLen:]
	}
	return a
}

// startHistory samples the figures in the background while the program runs.
func startHistory() {
	histOnce.Do(func() {
		go func() {
			for {
				s := statsView()
				histMu.Lock()
				histCPU = push(histCPU, num(s["cpu"].(map[string]any)["percent"]))
				histGPU = push(histGPU, num(s["gpu"].(map[string]any)["percent"]))
				histMem = push(histMem, num(s["memory"].(map[string]any)["percent"]))
				histContext = push(histContext, num(s["context"].(map[string]any)["percent"]))
				histMu.Unlock()
				time.Sleep(3 * time.Second)
			}
		}()
	})
}

// statsWithHistory: the figures plus their last two minutes, oldest first, for drawing graphs.
func statsWithHistory() map[string]any {
	s := statsView()
	out := map[string]any{}
	for k, v := range s {
		out[k] = v
	}
	histMu.Lock()
	out["history"] = map[string]any{"everySeconds": 3, "cpu": append([]float64{}, histCPU...), "gpu": append([]float64{}, histGPU...),
		"memory": append([]float64{}, histMem...), "context": append([]float64{}, histContext...)}
	histMu.Unlock()
	return out
}

// statsView gathers the figures; asked more often than once a second it gives the same answer.
func statsView() map[string]any {
	statsMu.Lock()
	defer statsMu.Unlock()
	if statsLast != nil && time.Since(statsAt) < time.Second {
		return statsLast
	}
	mc := detectMachine()
	st := modelState()
	model := map[string]any{"state": st, "name": "", "title": "", "engine": "", "engineTitle": "", "ctx": 0, "memoryGB": 0.0}
	ctxSize := 0
	if st != "off" {
		ctxSize = readInt(runf("llama.ctx"), 0)
		model["ctx"] = ctxSize
		if m := findModel(readTrim(runf("llama.model"))); m != nil {
			model["name"], model["title"], model["engine"], model["engineTitle"] = m.Name, m.Title, m.engine(), engineTitle(m.engine())
			mem := float64(procMiB(readInt(runf("llama.pid"), 0))) / 1024
			if m.engine() == "splash" {
				if g := splashMemoryGB(enginePort()); g > 0 {
					mem = g
				}
			}
			model["memoryGB"] = round1(mem)
		}
	}
	lastUse.Lock()
	used, speed, isBusy, total := lastUse.Prompt+lastUse.Completion, lastUse.Speed, lastUse.Busy > 0, lastUse.Total
	if st == "off" || lastUse.Model != readTrim(runf("llama.model")) {
		used, speed = 0, 0
	}
	lastUse.Unlock()
	pct := 0.0
	if ctxSize > 0 {
		pct = round1(100 * float64(used) / float64(ctxSize))
	}
	usedRAM, totalRAMb := ramUse()
	ram := map[string]any{"usedGB": round1(float64(usedRAM) / (1 << 30)), "totalGB": round1(float64(totalRAMb) / (1 << 30)), "percent": 0}
	if totalRAMb > 0 {
		ram["percent"] = int(100 * usedRAM / totalRAMb)
	}
	gpu := map[string]any{"name": mc.GPU, "percent": -1} // -1: this computer does not tell
	if p, u, t, ok := nvidiaLoad(); ok {
		gpu["percent"], gpu["vramUsedGB"], gpu["vramTotalGB"] = p, u, t
	} else if runtime.GOOS == "darwin" {
		gpu["percent"] = macGPULoad()
		if mc.GPU == "" {
			gpu["name"] = mc.Chip
		}
	}
	statsLast = map[string]any{
		"model":   model,
		"context": map[string]any{"used": used, "size": ctxSize, "percent": pct}, // of the page's chat: its last answer
		"speed":   map[string]any{"tokensPerSecond": round1(speed), "tokensWritten": total},
		"busy":    isBusy,
		"memory":  ram,
		"cpu":     map[string]any{"percent": cpuLoad()},
		"gpu":     gpu,
		"mode":    map[bool]string{true: "offline", false: "normal"}[isOffline()],
	}
	statsAt = time.Now()
	return statsLast
}

// num reads a figure whether it came straight from the program (int) or through JSON (float64).
func num(v any) float64 {
	switch n := v.(type) {
	case int:
		return float64(n)
	case float64:
		return n
	}
	return -1
}

// statsLines: the same figures as a few short lines of text (the Windows and Linux tray menus).
func statsLines(s map[string]any) []string {
	m := s["model"].(map[string]any)
	if m["state"] == "off" {
		return []string{"No model is running"}
	}
	c, sp, mem, gpu := s["context"].(map[string]any), s["speed"].(map[string]any), s["memory"].(map[string]any), s["gpu"].(map[string]any)
	state := ""
	if m["state"] == "loading" {
		state = " (loading)"
	} else if s["busy"] == true {
		state = " (answering)"
	}
	lines := []string{fmt.Sprintf("%v on %v%s", m["name"], m["engineTitle"], state),
		fmt.Sprintf("Context  %v%%  (%v of %v tokens)", c["percent"], c["used"], c["size"])}
	if v := num(sp["tokensPerSecond"]); v > 0 {
		lines = append(lines, fmt.Sprintf("Speed  %v tokens a second", v))
	}
	lines = append(lines, fmt.Sprintf("Memory  %v%%  (model %v GB)", mem["percent"], m["memoryGB"]))
	load := fmt.Sprintf("Processor  %v%%", s["cpu"].(map[string]any)["percent"])
	if p := num(gpu["percent"]); p >= 0 {
		load += fmt.Sprintf("   Graphics  %d%%", int(p))
	}
	return append(lines, load)
}
