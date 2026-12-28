package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Measuring the context: find the largest context (how much text the model keeps in mind) this
// computer can give a model. Method, as in the scripts: start at 32K with detailed logging so
// llama.cpp prints its memory plan, work out what one token of context costs, compute the largest
// size that fits the computer and the graphics memory, then start at that size and require that the
// engine says it fits and that the model answers.

// measuring is true while a context measurement runs: nothing else may start or stop a model then.
var measuring atomic.Bool

var (
	forceCtx  int      // when > 0, startLlama uses this context
	extraArgs []string // extra llama-server arguments for the next start
)

var (
	projRe  = regexp.MustCompile(`projected to use (\d+) MiB of device memory vs\. (\d+)`)
	leaveRe = regexp.MustCompile(`will leave \d+ >= (\d+) MiB`)
	tableRe = regexp.MustCompile(`common_memory_breakdown_print: \|[^|]*- [^|]*\|(.*)`)
	numRe   = regexp.MustCompile(`\d+`)
	trainRe = regexp.MustCompile(`"n_ctx_train":(\d+)`)
)

// ctxProjection reads the engine's log: planned and free graphics memory, the margin it keeps, and
// the memory of the context itself summed over the model and its speed-up helper (all in MiB).
func ctxProjection() (planned, free, margin, ctxMiB int) {
	b, _ := os.ReadFile(logPath())
	margin = 2000
	for _, l := range strings.Split(string(b), "\n") {
		if m := projRe.FindStringSubmatch(l); m != nil {
			planned, _ = strconv.Atoi(m[1])
			free, _ = strconv.Atoi(m[2])
		}
		if m := leaveRe.FindStringSubmatch(l); m != nil {
			margin, _ = strconv.Atoi(m[1])
		}
		if m := tableRe.FindStringSubmatch(l); m != nil {
			var v []int
			for _, s := range numRe.FindAllString(m[1], -1) {
				n, _ := strconv.Atoi(s)
				v = append(v, n)
			}
			if strings.Contains(l, "- Host") {
				if len(v) >= 3 {
					ctxMiB += v[2]
				}
			} else if len(v) >= 6 {
				ctxMiB += v[4]
			}
		}
	}
	return
}

func ctxStart(m *Model, ctx int, j *Job) bool {
	forceCtx, extraArgs = ctx, []string{"-lv", "4"}
	defer func() { forceCtx, extraArgs = 0, nil }()
	if err := startEngine(m, j); err != nil {
		return false
	}
	for i := 0; i < 600 && modelState() == "loading"; i++ {
		if j != nil && j.cancelled() {
			return false
		}
		time.Sleep(time.Second)
	}
	return modelState() == "ready"
}

func ctxK(n int) string {
	if n >= 1048576 {
		return strconv.Itoa((n+524288)/1048576) + "M"
	}
	return strconv.Itoa((n+512)/1024) + "K"
}

// measureContext returns the chosen context and a plain sentence about it. It puts back the model
// that was running before: measuring has to stop and start the engine many times.
func measureContext(name string, j *Job) (int, string, error) {
	before := runningModel()
	n, msg, err := measureRun(name, j)
	if before != nil && modelState() == "off" {
		startModel(before.Name, nil)
	}
	return n, msg, err
}

func measureRun(name string, j *Job) (int, string, error) {
	m := resolve(name)
	if m == nil {
		return 0, "", fmt.Errorf("unknown model %q", name)
	}
	if m.engine() != "llama" {
		return 0, m.Fam + " runs here on a fast Mac engine, which sizes its context by itself. Nothing to measure.", nil
	}
	if f := m.fit(); f == "big" || f == "missing" {
		return 0, "", fmt.Errorf("%s does not fit on this computer", m.Fam)
	}
	if !m.have() {
		return 0, "", fmt.Errorf("%s is not on the drive yet; download it first", m.Fam)
	}
	say := func(s string) {
		if j != nil {
			j.say(s)
		}
	}
	if !measuring.CompareAndSwap(false, true) {
		return 0, "", errors.New("another measurement is running; wait until it is done")
	}
	defer measuring.Store(false)
	stopped := func() bool { return j != nil && j.cancelled() }
	const c0 = 32768
	say("1 of 2: loading the model and reading its memory use")
	if !ctxStart(m, c0, j) {
		stopEngine()
		if stopped() {
			return 0, "", errors.New("the measurement was stopped; nothing was changed")
		}
		return 0, "", fmt.Errorf("%s did not start", m.Name)
	}
	train := m.Ctx
	if r, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/v1/models", portLlama)); err == nil {
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if g := trainRe.FindSubmatch(b); g != nil {
			train, _ = strconv.Atoi(string(g[1]))
		}
	}
	planned, free, margin, ctxMiB := ctxProjection()
	rss := procMiB(ourPid("llama"))
	if ctxMiB <= 0 {
		stopEngine()
		return 0, "", fmt.Errorf("the engine did not report its memory use; the default context stays in use")
	}
	mc := detectMachine()
	limit := mc.BudgetGB * 1024
	if mc.OS == "mac" {
		limit = (mc.BudgetGB - 4) * 1024 // room for the system
	}
	per := float64(ctxMiB) / c0
	maxTok := c0 + float64(limit-rss)/per // the whole computer
	if free > 0 {                         // graphics memory, with the margin the engine keeps
		if g := c0 + float64(free-margin-planned)/per; g < maxTok {
			maxTok = g
		}
	}
	pick, why := 0, "this computer's memory"
	for _, r := range []int{8192, 16384, 32768, 49152, 65536, 98304, 131072, 196608, 262144, 393216, 524288, 786432, 1048576} {
		if float64(r) <= maxTok && r <= train {
			pick = r
		}
	}
	if float64(train) <= maxTok {
		pick, why = train, "the model's own maximum"
	}
	if pick < 8192 {
		pick = 8192
	}
	// prove it: start at that size; the engine must say it fits as it is, and the model must answer
	for try := 0; ; {
		say("2 of 2: checking " + ctxK(pick))
		ok := ctxStart(m, pick, j) && procMiB(ourPid("llama")) <= limit
		if ok && free > 0 {
			b, _ := os.ReadFile(logPath())
			ok = strings.Contains(string(b), "no changes needed")
		}
		if ok {
			_, err := chatOnce(portLlama, m.Name, "Say only: ok", 16, 300*time.Second)
			ok = err == nil
		}
		if ok {
			break
		}
		if stopped() { // stopped by the user: do not mistake that for "does not fit"
			stopEngine()
			return 0, "", errors.New("the measurement was stopped; nothing was changed")
		}
		try++
		why = "this computer's memory"
		if try >= 4 || pick <= 8192 {
			stopEngine()
			return 0, "", fmt.Errorf("could not find a context size that holds; the default stays in use")
		}
		pick /= 2
		if pick < 8192 {
			pick = 8192
		}
	}
	rss = procMiB(ourPid("llama"))
	stopEngine()
	writeFile(ai("ctx-measured", m.Name), strconv.Itoa(pick))
	msg := fmt.Sprintf("%s: context set to %s tokens (%d), limited by %s. The model's own maximum is %s. At %s it uses about %.1f GB here; each 10,000 tokens cost about %.0f MB.",
		m.Fam, ctxK(pick), pick, why, ctxK(train), ctxK(pick), float64(rss)/1024, per*10000)
	if readInt(ai("ctx"), 0) > 0 {
		msg += " Note: a fixed context size is set in Settings, which overrides this; set it to automatic to use the measured size."
	}
	return pick, msg, nil
}
