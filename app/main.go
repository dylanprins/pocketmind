package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"
)

func say(format string, a ...any) { fmt.Printf("  "+format+"\n", a...) }
func fail(err error) int          { fmt.Fprintln(os.Stderr, "  ✗ "+err.Error()); return 1 }

func askYes(q string) bool {
	if os.Getenv("POCKETMIND_YES") == "1" {
		return true
	}
	fmt.Printf("  %s [y/N] ", q)
	l, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	l = strings.ToLower(strings.TrimSpace(l))
	return l == "y" || l == "yes"
}

// progress prints a job's progress on one line until it ends.
func follow(j *Job) error {
	last := ""
	_, cols := ttySize()
	for {
		jobsMu.Lock()
		state, msg := j.State, j.Message
		jobsMu.Unlock()
		done, total := atomic.LoadInt64(&j.DoneBytes), atomic.LoadInt64(&j.TotalBytes)
		line := msg
		if total > 0 {
			line = fmt.Sprintf("%s  %.1f of %.1f GB  %s", j.Label, gb(done), gb(total), msg)
		}
		if line != last && line != "" {
			fmt.Printf("\r\033[K  %.*s", cols-3, line) // cut, so it never wraps
			last = line
		}
		if state != "running" {
			fmt.Print("\r\033[K")
			if state == "failed" {
				return fmt.Errorf("%s", msg)
			}
			return nil
		}
		time.Sleep(100 * time.Millisecond) // short: an agent that is installed already must open at once
	}
}

// followed runs fn as a job and prints its progress in this terminal.
func followed(label string, fn func(j *Job) error) error {
	return follow(runJob("agent", label, "", 0, fn))
}

func printStatus() {
	mc := detectMachine()
	say("Computer   %s", mc.line())
	switch st := modelState(); st {
	case "ready":
		say("AI model   ● %s running · http://localhost:%d", readTrim(runf("llama.model")), enginePort())
	case "loading":
		say("AI model   ◐ %s loading", readTrim(runf("llama.model")))
	default:
		say("AI model   ○ stopped")
	}
	if isOffline() {
		if kiwixState() == "ready" {
			say("Mode       offline · library on, %d archives · http://localhost:%d", readInt(runf("kiwix.count"), 0), portKiwix)
		} else {
			say("Mode       offline · library stopped")
		}
	} else {
		say("Mode       normal · web search on")
	}
	say("Drive      %s · %d GB free", dataDir, int(gb(freeBytes(dataDir))))
}

func printModels() {
	rec := recommended()
	fmt.Printf("\n  %-18s %-30s %6s  %s\n", "NAME", "RUNS HERE AS", "NEEDS", "ON THIS COMPUTER")
	for _, fam := range families() {
		m := resolve(fam)
		tag := m.fit()
		if tag == "big" {
			tag = "too big"
		}
		if !m.have() && m.fit() != "missing" {
			tag += fmt.Sprintf(" · download %.1f GB", gb(sumBytes(m.missing())))
		}
		if rec != nil && rec.Fam == fam {
			tag += " · recommended"
		}
		fmt.Printf("  %-18s %-30s %3d GB  %s\n", fam, m.Name+" ("+engineTitle(m.engine())+")", m.MemGB, tag)
		fmt.Printf("      %s\n", m.Blurb)
	}
	fmt.Printf("\n  Engine: %s. Choose with: pocketmind engine auto|llama|splash|omlx\n\n", engineTitle(enginePref()))
}

func cliWorkdir(arg string) string {
	if arg != "" {
		return arg
	}
	if w := os.Getenv("WORKDIR"); w != "" {
		return w
	}
	wd, _ := os.Getwd()
	home, _ := os.UserHomeDir()
	if wd != "" && wd != kitDir && wd != home && wd != "/" && !strings.HasPrefix(wd, kit("bin")) {
		return wd
	}
	return ""
}

const usage = `Pocketmind: your own AI, wherever you plug in.

  pocketmind                      open Pocketmind in the browser
  pocketmind menu                 the same as a text menu in this terminal
  pocketmind quit [--stop]        close Pocketmind (--stop: also stop the model)
  pocketmind stats [--json]       live figures: model, context use, speed, memory, processor, graphics
  pocketmind status | models      what is running / the models
  pocketmind start [model]        start a model (the recommended one when none is named)
  pocketmind stop                 stop everything
  pocketmind agent claude|pi|hermes [folder]   open an agent in this terminal
  pocketmind hermes chat|install|stop|remove   Hermes Agent, installed from its makers on first use
  pocketmind engine [auto|llama|splash|omlx]   which engine runs the models
  pocketmind offline [on|off]     offline mode: no web, the agents use the offline library
  pocketmind download MODEL [engine] | remove MODEL [engine]
  pocketmind libraries | download-library NAME | remove-library NAME
  pocketmind location [pick|FOLDER|default]    where models and libraries are kept
  pocketmind context [MODEL]      show each model's context size, or measure the largest that fits for one
  pocketmind text FILE            print the text of a document (PDF, Word, Excel, PowerPoint, EPUB...)
  pocketmind web search|read|check             the web tool the agents use
  pocketmind version
`

// uiAlive: does a Pocketmind page answer at this address?
func uiAlive(base string) bool {
	c := http.Client{Timeout: 2 * time.Second}
	r, err := c.Get(base + "/mark.svg")
	if err != nil {
		return false
	}
	r.Body.Close()
	return r.StatusCode == 200
}

// askInstallHermes installs Hermes when it is not there yet, after saying what that means and asking.
func askInstallHermes() error {
	if hermesInstalled() {
		return nil
	}
	if err := hermesContext(); err != nil { // before the question, not after the answer
		return err
	}
	say("Hermes Agent is a separate program by Nous Research (hermesagent.com). It is downloaded from its makers: about 6 GB on this computer, several minutes.")
	if !askYes("Download and install Hermes now?") {
		return fmt.Errorf("Hermes was not installed")
	}
	return installHermes(nil)
}

// openPage: the address of the running Pocketmind page and its key ("" when none is open).
func openPage() (base, key string) {
	u := readTrim(runf("ui.url"))
	if i := strings.Index(u, "/?k="); i > 0 {
		return u[:i], u[i+4:]
	}
	return "", ""
}

func arg(a []string, i int) string {
	if len(a) > i {
		return a[i]
	}
	return ""
}

func main() { os.Exit(run(os.Args[1:])) }

func run(a []string) int {
	cmd := arg(a, 0)
	if cmd == "web" { // used by the agents: no catalog needed, must start fast
		return cmdWeb(a[1:])
	}
	initPaths()
	ttyColours()
	loadCatalog()
	if len(models) == 0 && cmd != "version" {
		return fail(fmt.Errorf("the catalog was not found next to the program (looked in %s)", kit("catalog")))
	}
	switch cmd {
	case "", "serve", "app":
		// already open on this computer? then just show its page again
		if base, key := openPage(); base != "" && cmd != "serve" && uiAlive(base) {
			openBrowser(base + "/?k=" + key)
			return 0
		}
		if err := serve(arg(a, 1) != "--no-open"); err != nil {
			return fail(err)
		}
	case "quit": // pocketmind quit [--stop]: end the running program (used by the menu bar and tray icons)
		base, key := openPage()
		if base == "" || !uiAlive(base) {
			say("Pocketmind is not open.")
			return 0
		}
		body := `{"stop":false}`
		if arg(a, 1) == "--stop" {
			body = `{"stop":true}`
		}
		req, _ := http.NewRequest("POST", base+"/api/quit", strings.NewReader(body))
		req.Header.Set("X-PM-Token", key)
		req.Header.Set("Content-Type", "application/json")
		r, err := (&http.Client{Timeout: 60 * time.Second}).Do(req)
		if err != nil {
			return fail(err)
		}
		r.Body.Close()
		say("Pocketmind is closed.")
	case "stats": // pocketmind stats [--json]: the live figures of the running program
		base, key := openPage()
		if base == "" {
			say("Pocketmind is not open.")
			return 1
		}
		req, _ := http.NewRequest("GET", base+"/api/stats", nil)
		req.Header.Set("X-PM-Token", key)
		r, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
		if err != nil {
			say("Pocketmind is not open.")
			return 1
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		if arg(a, 1) == "--json" {
			fmt.Println(string(b))
			return 0
		}
		var s map[string]any
		if json.Unmarshal(b, &s) != nil || s["model"] == nil {
			return fail(fmt.Errorf("the figures could not be read"))
		}
		for _, l := range statsLines(s) {
			fmt.Println(l)
		}
	case "version":
		fmt.Println("Pocketmind " + Version)
	case "help", "-h", "--help":
		fmt.Print(usage)
	case "status":
		fmt.Println()
		printStatus()
		fmt.Println()
	case "models":
		printModels()
	case "start":
		name := arg(a, 1)
		if name == "" {
			if r := recommended(); r != nil {
				name = r.Name
			}
		}
		if err := follow(startModelJob(name)); err != nil {
			return fail(err)
		}
		say("✓ %s is ready", readTrim(runf("llama.model")))
		printStatus()
	case "stop":
		stopAll()
		say("✓ Stopped.")
	case "engine":
		switch e := arg(a, 1); e {
		case "":
			say("Engine: %s", engineTitle(enginePref()))
		case "auto", "llama", "splash", "omlx":
			writeFile(ai("engine"), e)
			say("✓ Engine: %s", engineTitle(e))
		default:
			return fail(fmt.Errorf("use: pocketmind engine auto|llama|splash|omlx"))
		}
	case "offline":
		switch arg(a, 1) {
		case "on":
			setOffline(true)
			say("✓ Offline mode is ON: the agents use the offline library on the drive and never the internet.")
		case "off":
			setOffline(false)
			say("✓ Offline mode is OFF: the agents can search the web.")
		default:
			if isOffline() {
				say("Offline mode: on")
			} else {
				say("Offline mode: off")
			}
		}
	case "download", "remove":
		name, eng := arg(a, 1), arg(a, 2)
		var m *Model
		if eng != "" {
			fam := name
			if x := findModel(name); x != nil {
				fam = x.Fam
			}
			for _, x := range models {
				if x.Fam == fam && x.engine() == eng {
					m = x
				}
			}
		} else {
			m = resolve(name)
		}
		if m == nil {
			return fail(fmt.Errorf("unknown model; see: pocketmind models"))
		}
		p := findPack(m.File)
		if cmd == "download" {
			files := p.missing()
			if len(files) == 0 {
				say("✓ %s is already on the drive.", p.label())
				return 0
			}
			say("%s: %s to download (%d files).", p.label(), gbText(sumBytes(files)), len(files))
			if err := follow(runJob("model", p.label(), p.ID, sumBytes(files), func(j *Job) error { return fetchAll(files, modelPath, j) })); err != nil {
				return fail(err)
			}
			say("✓ %s is on the drive.", p.label())
			return 0
		}
		files := p.removable()
		if len(files) == 0 {
			say("Nothing of %s is on the drive.", p.label())
			return 0
		}
		say("Removing %s deletes %d files and frees %s. It can be downloaded again.", p.label(), len(files), gbText(sumBytes(files)))
		if !askYes("Delete these files?") {
			say("Nothing was deleted.")
			return 1
		}
		if err := removePack(p); err != nil {
			return fail(err)
		}
		say("✓ %s was removed from the drive.", p.label())
	case "libraries":
		fmt.Printf("\n  %-52s %9s  %s\n", "LIBRARY ARCHIVE", "SIZE", "ON THE DRIVE")
		for _, l := range libraries {
			on := "no"
			if libFile(l) != "" {
				on = "yes"
			}
			n := libName(l)
			if len(n) > 52 {
				n = n[:52]
			}
			fmt.Printf("  %-52s %6.1f GB  %s\n", n, gb(l.Bytes), on)
		}
		fmt.Println()
	case "download-library", "remove-library":
		l := findLibrary(arg(a, 1))
		if l == nil || arg(a, 1) == "" {
			return fail(fmt.Errorf("no library archive matches %q; see: pocketmind libraries", arg(a, 1)))
		}
		if cmd == "download-library" {
			if libFile(*l) != "" {
				say("✓ %s is already on the drive.", libName(*l))
				return 0
			}
			f := *l
			if err := follow(downloadLibrary(f)); err != nil {
				return fail(err)
			}
			say("✓ %s is on the drive.", libName(f))
			return 0
		}
		if libFile(*l) == "" {
			say("%s is not on the drive.", libName(*l))
			return 0
		}
		say("Removing %s frees %s. It can be downloaded again.", libName(*l), gbText(l.Bytes))
		if !askYes("Delete this file?") {
			say("Nothing was deleted.")
			return 1
		}
		if err := removeLibrary(*l); err != nil {
			return fail(err)
		}
		say("✓ %s was removed.", libName(*l))
	case "location":
		switch p := arg(a, 1); p {
		case "":
			say("Models and libraries are kept in: %s", dataDir)
		case "pick":
			f := pickFolder("Folder for the models and libraries")
			if f == "" {
				say("No folder was chosen.")
				return 1
			}
			if err := setLocation(f); err != nil {
				return fail(err)
			}
			say("✓ Models and libraries are now kept in: %s", dataDir)
		default:
			if err := setLocation(p); err != nil {
				return fail(err)
			}
			say("✓ Models and libraries are now kept in: %s", dataDir)
		}
	case "agent":
		var err error
		rest := []string{}
		if s := os.Getenv("AGENT_ARGS"); s != "" {
			rest = strings.Fields(s)
		}
		switch arg(a, 1) {
		case "claude":
			err = runClaude(cliWorkdir(arg(a, 2)), os.Getenv("CLAUDE_MODE"), rest)
		case "pi":
			err = runPi(cliWorkdir(arg(a, 2)), rest)
		case "hermes":
			err = runHermes(cliWorkdir(arg(a, 2)))
		default:
			return fail(fmt.Errorf("use: pocketmind agent claude|pi|hermes [folder]"))
		}
		if err != nil {
			fail(err)
			if os.Getenv("AGENT_ARGS") == "" { // opened in a window of its own: keep the message readable
				fmt.Print("\n  Press Enter to close. ")
				bufio.NewReader(os.Stdin).ReadString('\n')
			}
			return 1
		}
	case "hermes":
		switch arg(a, 1) {
		case "install":
			if err := askInstallHermes(); err != nil {
				return fail(err)
			}
			say("✓ Hermes is installed.")
		case "chat", "":
			if err := ensureReady(); err != nil {
				return fail(err)
			}
			if err := askInstallHermes(); err != nil {
				return fail(err)
			}
			link, err := hermesChatLink()
			if err != nil {
				return fail(err)
			}
			openBrowser(link)
			say("✓ Hermes chat is open in your browser (http://127.0.0.1:%d).", portHermes)
		case "stop":
			stopHermes()
			say("✓ Hermes stopped.")
		case "remove":
			if !askYes("Remove Hermes and its chats and memory from this computer (" + hermesDir() + ")?") {
				return 1
			}
			if err := removeHermes(); err != nil {
				return fail(err)
			}
			say("✓ Hermes was removed from this computer.")
		default:
			return fail(fmt.Errorf("use: pocketmind hermes chat|install|stop|remove"))
		}
	case "context":
		name := arg(a, 1)
		if name == "" {
			fmt.Printf("\n  %-18s %10s  %s\n", "NAME", "CONTEXT", "WHERE IT COMES FROM")
			for _, fam := range families() {
				m := resolve(fam)
				src := "default (not measured here yet)"
				if m.engine() != "llama" {
					src = "fast Mac engine: sized by the engine"
				} else if readInt(ai("ctx-measured", m.Name), 0) > 0 {
					src = "measured on this computer"
				}
				fmt.Printf("  %-18s %10s  %s\n", fam, ctxK(m.ctx()), src)
			}
			fmt.Println()
			return 0
		}
		say("Measuring the context size for %s. The model is started twice; this takes a minute or two for a big model.", name)
		j := runJob("measure", "", name, 0, func(j *Job) error {
			_, msg, err := measureContext(name, j)
			if err == nil {
				j.say(msg)
			}
			return err
		})
		if err := follow(j); err != nil {
			return fail(err)
		}
		say("✓ %s", j.Message)
	case "text": // pocketmind text FILE: print the text of a document (PDF, Word, Excel...)
		b, err := os.ReadFile(arg(a, 1))
		if err != nil {
			return fail(err)
		}
		t, pages, err := fileText(arg(a, 1), b)
		if err != nil {
			return fail(err)
		}
		fmt.Printf("[%d pages, %d characters]\n%s\n", pages, len([]rune(t)), t) // pages: also slides or sheets
	case "menu":
		return cmdMenu()
	case "mcp-library":
		return cmdMCPLibrary()
	default:
		fmt.Print(usage)
		return 2
	}
	return 0
}
