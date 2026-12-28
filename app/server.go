package main

import (
	"bytes"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed web
var webFS embed.FS

var uiToken string

func jsonOut(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}

func jsonErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func body(r *http.Request) map[string]any {
	m := map[string]any{}
	json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&m)
	return m
}
func str(m map[string]any, k string) string { s, _ := m[k].(string); return s }

// api wraps a handler: only this computer, only with the session token, only the right method.
// busyPaths may not run while a context measurement is going on: they would start or stop a model under it.
var busyPaths = map[string]bool{"/api/models/start": true, "/api/models/measure": true, "/api/agents/open": true, "/api/engine": true, "/api/stop": true}

func api(method string, h func(w http.ResponseWriter, r *http.Request)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if measuring.Load() && busyPaths[r.URL.Path] {
			jsonErr(w, 409, "Pocketmind is measuring a model's context right now; wait until that is done, or stop it under Downloads")
			return
		}
		host, _, _ := net.SplitHostPort(r.Host)
		if host != "127.0.0.1" && host != "localhost" {
			jsonErr(w, 403, "this page only works on this computer")
			return
		}
		tok := r.Header.Get("X-PM-Token")
		if tok == "" {
			if c, err := r.Cookie("pm_token"); err == nil {
				tok = c.Value
			}
		}
		if tok != uiToken {
			jsonErr(w, 401, "this page was opened without its key; open Pocketmind again from its launcher")
			return
		}
		if r.Method != method {
			jsonErr(w, 405, "wrong kind of request")
			return
		}
		h(w, r)
	}
}

func stateView() map[string]any {
	mc := detectMachine()
	st := modelState()
	model := map[string]any{"state": st, "name": "", "family": "", "port": 0, "ctx": 0, "engine": "", "vision": false}
	running := ""
	if st != "off" {
		if m := findModel(readTrim(runf("llama.model"))); m != nil {
			model["name"], model["family"], model["engine"] = m.Name, m.Fam, m.engine()
			running = m.engine()
		}
		model["port"], model["ctx"] = enginePort(), readInt(runf("llama.ctx"), 0)
		model["chatPage"] = exists(runf("chatpage"))
		model["vision"] = modelVision()
	}
	rec := ""
	if r := recommended(); r != nil {
		rec = r.Fam
	}
	mode := "normal"
	if isOffline() {
		mode = "offline"
	}
	return map[string]any{
		"version": Version, "machine": mc, "machineLine": mc.line(), "mode": mode,
		"engine":  map[string]any{"pref": enginePref(), "running": running},
		"model":   model,
		"library": map[string]any{"state": kiwixState(), "count": readInt(runf("kiwix.count"), 0), "port": portKiwix},
		"hermes":  map[string]any{"installed": hermesInstalled(), "running": hermesRunning()},
		"dataDir": dataDir, "kitDir": kitDir, "ctxSetting": readInt(ai("ctx"), 0), "freeGB": int(gb(freeBytes(dataDir))), "recommended": rec,
	}
}

func modelsView() []map[string]any {
	run := runningModel()
	rec := recommended()
	allPacks := packs()
	var out []map[string]any
	for _, fam := range families() {
		m := resolve(fam)
		if m == nil {
			continue
		}
		var ps []map[string]any
		for _, p := range allPacks {
			if p.Fam != fam {
				continue
			}
			ps = append(ps, map[string]any{"id": p.ID, "engines": p.engineIDs(), "engineTitles": p.Engines, "onDrive": p.have(),
				"sizeGB": round1(gb(sumBytes(p.removable()))), "missingGB": round1(gb(sumBytes(p.missing())))})
		}
		v := map[string]any{"family": fam, "runsAs": m.Name, "engine": m.engine(), "engineTitle": engineTitle(m.engine()),
			"title": m.Title, "blurb": m.Blurb, "memGB": m.MemGB, "fit": m.fit(), "onDrive": m.have(),
			"missingGB": round1(gb(sumBytes(m.missing()))), "speedHere": atoiSafe(speedHere(m.Name)), "speedM4": 0,
			"running": run != nil && run.Fam == fam, "recommended": rec != nil && rec.Fam == fam, "packs": ps, "ctx": m.ctx(), "ctxMeasured": readInt(ai("ctx-measured", m.Name), 0), "canMeasure": m.engine() == "llama"}
		if m.Stats != nil {
			v["speedM4"] = atoiSafe(m.Stats.Speed)
			v["stats"] = map[string]string{"coding": m.Stats.Code, "knowledge": m.Stats.Know, "reasoning": m.Stats.Reas, "dutch": m.Stats.NL, "images": m.Stats.Img, "library": m.Stats.Lib}
		}
		out = append(out, v)
	}
	return out
}

func atoiSafe(s string) int { n, _ := strconv.Atoi(strings.TrimSpace(s)); return n }

func round1(f float64) float64 { return float64(int(f*10+0.5)) / 10 }

func enginesView() []map[string]any {
	run := ""
	if m := runningModel(); m != nil {
		run = m.engine()
	}
	pref := enginePref()
	row := func(id, note string, ok bool) map[string]any {
		return map[string]any{"id": id, "title": engineTitle(id), "supported": ok, "running": run == id, "chosen": pref == id, "note": note}
	}
	return []map[string]any{
		row("auto", "Pocketmind picks the fastest engine this computer can use for each model.", true),
		row("llama", "Runs every model, on every computer.", true),
		row("splash", "The fastest for Qwen4. Needs a Mac with an M3 or newer and macOS 26.4 or newer.", splashSupported()),
		row("omlx", "A fast engine for Qwen4 on any Apple Silicon Mac. A backup for Splash.", omlxSupported()),
	}
}

func softwareView() []map[string]any {
	type item struct {
		id, title string
		inst      bool
	}
	items := []item{{"llama", "llama.cpp (engine)", exists(llamaBin())}, {"kiwix", "Kiwix (library server)", exists(kiwixBin())},
		{"claude", "Claude Code", exists(claudeBin())}, {"pi", "Pi", exists(piBin())}}
	if splashSupported() {
		items = append(items, item{"splash", "Splash (engine)", splashApp() != ""})
	}
	if omlxSupported() {
		items = append(items, item{"omlx", "oMLX (engine)", exists(omlxBin())})
	}
	var out []map[string]any
	for _, it := range items {
		v := ""
		if it.id == "llama" {
			v = llamaVariant()
		}
		s := softRow(it.id, v)
		if s == nil {
			continue
		}
		out = append(out, map[string]any{"id": it.id, "title": it.title, "installed": it.inst, "onDrive": exists(softPath(s.Path)), "sizeMB": int(s.Bytes / 1e6)})
	}
	out = append(out, map[string]any{"id": "hermes", "title": "Hermes Agent (installed by its own installer)", "installed": hermesInstalled(), "onDrive": false, "sizeMB": 6000})
	return out
}

func installSoft(id string, j *Job) error {
	switch id {
	case "llama":
		return installLlama(j)
	case "kiwix":
		return installKiwix(j)
	case "claude":
		return installClaude(j)
	case "pi":
		return installPi(j)
	case "omlx":
		return installOMLX(j)
	case "hermes":
		return installHermes(j)
	case "splash":
		if splashApp() != "" {
			return nil
		}
		a, err := ensureSoft("splash", "", j)
		if err != nil {
			return err
		}
		return unpack(a, ai("splash", "app"), 0)
	}
	return fmt.Errorf("unknown program %q", id)
}

func softSize(id string) int64 {
	v := ""
	if id == "llama" {
		v = llamaVariant()
	}
	if s := softRow(id, v); s != nil && !exists(softPath(s.Path)) {
		return s.Bytes
	}
	return 0
}

// startJob starts a model in the background, as a job the page can follow.
func startModelJob(name string) *Job {
	label := name
	if m := resolve(name); m != nil {
		label = m.Fam
	}
	return runJob("start", "Starting "+label, label, 0, func(j *Job) error {
		m, err := startModel(name, j)
		if err != nil {
			return err
		}
		j.say("loading " + m.Name + " (big models take a minute or two)")
		if err := waitReady(j, 20*time.Minute); err != nil {
			return err
		}
		if isOffline() {
			startKiwix(j)
		}
		j.say("")
		return nil
	})
}

func guideFiles() []string {
	es := globClean(kit("guides", "*.md"))
	sort.Strings(es)
	return append([]string{kit("README.md")}, es...)
}

func serve(open bool) error {
	b := make([]byte, 16)
	rand.Read(b)
	uiToken = hex.EncodeToString(b)
	mux := http.NewServeMux()

	mux.HandleFunc("/api/state", api("GET", func(w http.ResponseWriter, r *http.Request) { jsonOut(w, stateView()) }))
	mux.HandleFunc("/api/models", api("GET", func(w http.ResponseWriter, r *http.Request) { jsonOut(w, modelsView()) }))
	mux.HandleFunc("/api/engines", api("GET", func(w http.ResponseWriter, r *http.Request) { jsonOut(w, enginesView()) }))
	mux.HandleFunc("/api/software", api("GET", func(w http.ResponseWriter, r *http.Request) { jsonOut(w, softwareView()) }))
	mux.HandleFunc("/api/jobs", api("GET", func(w http.ResponseWriter, r *http.Request) { jsonOut(w, jobList()) }))
	mux.HandleFunc("/api/libraries", api("GET", func(w http.ResponseWriter, r *http.Request) {
		out := []map[string]any{}
		for _, l := range libraries {
			out = append(out, map[string]any{"id": l.Path, "name": libName(l), "sizeGB": round1(gb(l.Bytes)), "onDrive": libFile(l) != ""})
		}
		jsonOut(w, out)
	}))

	mux.HandleFunc("/api/models/start", api("POST", func(w http.ResponseWriter, r *http.Request) {
		m := body(r)
		if e := str(m, "engine"); e != "" {
			writeFile(ai("engine"), e)
		}
		fam := str(m, "family")
		if fam == "" {
			if rec := recommended(); rec != nil {
				fam = rec.Fam
			}
		}
		if resolve(fam) == nil {
			jsonErr(w, 400, "unknown model "+fam)
			return
		}
		jsonOut(w, map[string]any{"job": startModelJob(fam).ID})
	}))
	mux.HandleFunc("/api/stop", api("POST", func(w http.ResponseWriter, r *http.Request) { stopAll(); jsonOut(w, map[string]any{"ok": true}) }))
	mux.HandleFunc("/api/models/download", api("POST", func(w http.ResponseWriter, r *http.Request) {
		p := findPack(str(body(r), "pack"))
		if p == nil {
			jsonErr(w, 400, "unknown model files")
			return
		}
		files := p.missing()
		j := runJob("model", "Downloading "+p.label(), p.ID, sumBytes(files), func(j *Job) error { return fetchAll(files, modelPath, j) })
		jsonOut(w, map[string]any{"job": j.ID})
	}))
	mux.HandleFunc("/api/models/remove", api("POST", func(w http.ResponseWriter, r *http.Request) {
		p := findPack(str(body(r), "pack"))
		if p == nil {
			jsonErr(w, 400, "unknown model files")
			return
		}
		n, err := removePack(p)
		if err != nil {
			jsonErr(w, 400, err.Error())
			return
		}
		jsonOut(w, map[string]any{"ok": true, "freedGB": round1(gb(n))})
	}))
	mux.HandleFunc("/api/libraries/download", api("POST", func(w http.ResponseWriter, r *http.Request) {
		l := findLibrary(str(body(r), "id"))
		if l == nil {
			jsonErr(w, 400, "unknown library archive")
			return
		}
		f := *l
		j := runJob("library", "Downloading "+libName(f), f.Path, f.Bytes, func(j *Job) error {
			if err := fetchAll([]FileSrc{f}, libPath, j); err != nil {
				return err
			}
			refreshKiwix()
			return nil
		})
		jsonOut(w, map[string]any{"job": j.ID})
	}))
	mux.HandleFunc("/api/libraries/remove", api("POST", func(w http.ResponseWriter, r *http.Request) {
		l := findLibrary(str(body(r), "id"))
		if l == nil || libFile(*l) == "" {
			jsonErr(w, 400, "that library archive is not on the drive")
			return
		}
		os.Remove(libFile(*l))
		refreshKiwix()
		jsonOut(w, map[string]any{"ok": true})
	}))
	mux.HandleFunc("/api/library/start", api("POST", func(w http.ResponseWriter, r *http.Request) {
		j := runJob("start", "Starting the library", "library", 0, func(j *Job) error { return startKiwix(j) })
		jsonOut(w, map[string]any{"job": j.ID, "url": fmt.Sprintf("http://127.0.0.1:%d", portKiwix)})
	}))
	mux.HandleFunc("/api/engine", api("POST", func(w http.ResponseWriter, r *http.Request) {
		pref := str(body(r), "pref")
		switch pref {
		case "auto", "llama", "splash", "omlx":
		default:
			jsonErr(w, 400, "unknown engine")
			return
		}
		writeFile(ai("engine"), pref)
		res := map[string]any{"ok": true}
		// a model is running: move it to the chosen engine when that is another one
		if run := runningModel(); run != nil {
			if want := resolve(run.Fam); want != nil && want.Name != run.Name {
				res["job"] = startModelJob(run.Fam).ID
			}
		}
		jsonOut(w, res)
	}))
	mux.HandleFunc("/api/mode", api("POST", func(w http.ResponseWriter, r *http.Request) {
		off := str(body(r), "mode") == "offline"
		setOffline(off)
		if off && modelState() != "off" {
			runJob("start", "Starting the library", "library", 0, func(j *Job) error { return startKiwix(j) })
		}
		jsonOut(w, map[string]any{"ok": true})
	}))
	mux.HandleFunc("/api/software/install", api("POST", func(w http.ResponseWriter, r *http.Request) {
		id := str(body(r), "id")
		j := runJob("software", "Installing "+id, id, softSize(id), func(j *Job) error { return installSoft(id, j) })
		jsonOut(w, map[string]any{"job": j.ID})
	}))
	mux.HandleFunc("/api/hermes/remove", api("POST", func(w http.ResponseWriter, r *http.Request) {
		if err := removeHermes(); err != nil {
			jsonErr(w, 500, err.Error())
			return
		}
		jsonOut(w, map[string]any{"ok": true})
	}))
	mux.HandleFunc("/api/agents/open", api("POST", func(w http.ResponseWriter, r *http.Request) {
		m := body(r)
		agent, folder := str(m, "agent"), str(m, "folder")
		if folder != "" && !isDir(folder) {
			jsonErr(w, 400, "folder not found: "+folder)
			return
		}
		if agent == "hermes-chat" {
			j := runJob("start", "Opening Hermes chat", "hermes", 0, func(j *Job) error {
				if modelState() == "off" {
					if _, err := startModel(recommended().Name, j); err != nil {
						return err
					}
				}
				j.say("waiting for the model")
				if err := waitReady(j, 20*time.Minute); err != nil {
					return err
				}
				if err := installHermes(j); err != nil {
					return err
				}
				j.say("starting Hermes's chat window")
				link, err := hermesChatLink()
				if err != nil {
					return err
				}
				openBrowser(link)
				j.say("")
				return nil
			})
			jsonOut(w, map[string]any{"job": j.ID})
			return
		}
		if agent != "claude" && agent != "pi" && agent != "hermes" {
			jsonErr(w, 400, "unknown agent")
			return
		}
		dir := folder
		if dir == "" {
			dir = defaultWorkdir()
		}
		if err := openTerminal(dir, selfPath(), "agent", agent, dir); err != nil {
			jsonErr(w, 500, err.Error())
			return
		}
		jsonOut(w, map[string]any{"ok": true})
	}))
	mux.HandleFunc("/api/location", api("POST", func(w http.ResponseWriter, r *http.Request) {
		p := str(body(r), "path")
		if err := setLocation(p); err != nil {
			jsonErr(w, 400, err.Error())
			return
		}
		jsonOut(w, map[string]any{"ok": true, "dataDir": dataDir})
	}))
	mux.HandleFunc("/api/location/pick", api("POST", func(w http.ResponseWriter, r *http.Request) {
		p := pickFolder("Folder for the models and libraries")
		if p == "" {
			jsonOut(w, map[string]any{"ok": false, "dataDir": dataDir})
			return
		}
		if err := setLocation(p); err != nil {
			jsonErr(w, 400, err.Error())
			return
		}
		jsonOut(w, map[string]any{"ok": true, "dataDir": dataDir})
	}))
	mux.HandleFunc("/api/context", api("POST", func(w http.ResponseWriter, r *http.Request) {
		v := str(body(r), "value")
		if n, err := strconv.Atoi(v); err == nil && n >= 4096 {
			writeFile(ai("ctx"), strconv.Itoa(n))
		} else {
			os.Remove(ai("ctx"))
		}
		jsonOut(w, map[string]any{"ok": true})
	}))
	mux.HandleFunc("/api/models/measure", api("POST", func(w http.ResponseWriter, r *http.Request) {
		fam := str(body(r), "family")
		if resolve(fam) == nil {
			jsonErr(w, 400, "unknown model "+fam)
			return
		}
		j := runJob("measure", "Measuring the context for "+fam, fam, 0, func(j *Job) error {
			_, msg, err := measureContext(fam, j)
			if err == nil {
				j.say(msg)
			}
			return err
		})
		jsonOut(w, map[string]any{"job": j.ID})
	}))
	mux.HandleFunc("/api/stats", api("GET", func(w http.ResponseWriter, r *http.Request) { jsonOut(w, statsWithHistory()) }))
	// quit: stop the program itself; with "stop" also everything it started
	mux.HandleFunc("/api/quit", api("POST", func(w http.ResponseWriter, r *http.Request) {
		stop, _ := body(r)["stop"].(bool)
		jsonOut(w, map[string]any{"ok": true})
		go func() {
			time.Sleep(300 * time.Millisecond)
			quitProgram(stop)
		}()
	}))
	mux.HandleFunc("/api/jobs/cancel", api("POST", func(w http.ResponseWriter, r *http.Request) {
		id := str(body(r), "id")
		jobsMu.Lock()
		j := jobByID[id]
		jobsMu.Unlock()
		if j != nil {
			j.stop()
		}
		jsonOut(w, map[string]any{"ok": j != nil})
	}))
	mux.HandleFunc("/api/guides", api("GET", func(w http.ResponseWriter, r *http.Request) {
		out := []map[string]string{}
		for _, f := range guideFiles() {
			out = append(out, map[string]string{"name": strings.TrimSuffix(filepath.Base(f), ".md")})
		}
		jsonOut(w, out)
	}))
	mux.HandleFunc("/api/guides/", api("GET", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/api/guides/")
		for _, f := range guideFiles() {
			if strings.TrimSuffix(filepath.Base(f), ".md") == name {
				b, _ := os.ReadFile(f)
				w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				w.Write(b)
				return
			}
		}
		jsonErr(w, 404, "no such guide")
	}))
	// the page's chat: the program runs the conversation and the tools (chat.go)
	mux.HandleFunc("/api/chat", api("POST", chatHandler))
	anyMethod := func(h http.HandlerFunc) http.HandlerFunc { // same checks as api(), any method
		return func(w http.ResponseWriter, r *http.Request) { api(r.Method, h)(w, r) }
	}
	mux.HandleFunc("/api/chats", anyMethod(chatsHandler))
	mux.HandleFunc("/api/chats/", anyMethod(chatsHandler))
	// files the page cannot read itself: the text of a PDF, an Office file, a book (docs.go)
	mux.HandleFunc("/api/files/text", api("POST", func(w http.ResponseWriter, r *http.Request) {
		name, _ := url.QueryUnescape(r.Header.Get("X-File-Name"))
		b, err := io.ReadAll(io.LimitReader(r.Body, 40<<20+1))
		if err != nil || len(b) == 0 {
			jsonErr(w, 400, "the file could not be read")
			return
		}
		if len(b) > 40<<20 {
			jsonErr(w, 413, "that file is larger than 40 MB")
			return
		}
		text, pages, err := fileText(name, b)
		if !bytes.HasPrefix(b, []byte("%PDF-")) { // the page says "pages"; slides and sheets are not that
			pages = 0
		}
		if err == nil && strings.TrimSpace(text) == "" {
			err = fmt.Errorf("no text was found in %s", name)
		}
		if err != nil {
			jsonErr(w, 422, err.Error())
			return
		}
		r2 := []rune(text)
		cut := len(r2) > 200000
		if cut {
			text = string(r2[:200000])
		}
		jsonOut(w, map[string]any{"name": name, "text": text, "pages": pages, "truncated": cut})
	}))
	mux.HandleFunc("/api/folders/pick", api("POST", func(w http.ResponseWriter, r *http.Request) {
		jsonOut(w, map[string]any{"path": pickFolder("Folder to link to this chat")})
	}))

	sub, _ := fs.Sub(webFS, "web")
	files := http.FileServer(http.FS(sub))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.Host)
		if host != "127.0.0.1" && host != "localhost" {
			http.Error(w, "this page only works on this computer", 403)
			return
		}
		// the launcher opens /?k=<key>: that hands the page its key as a cookie, then the address is clean
		if k := r.URL.Query().Get("k"); k != "" {
			if k == uiToken {
				http.SetCookie(w, &http.Cookie{Name: "pm_token", Value: uiToken, Path: "/", SameSite: http.SameSiteStrictMode})
			}
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; connect-src 'self'")
		files.ServeHTTP(w, r)
	})

	port := portUI
	var ln net.Listener
	var err error
	for i := 0; i < 20; i++ {
		ln, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port+i))
		if err == nil {
			port += i
			break
		}
	}
	if err != nil {
		return err
	}
	url := fmt.Sprintf("http://127.0.0.1:%d/?k=%s", port, uiToken)
	writeFile(runf("ui.url"), url)
	fmt.Printf("\n  Pocketmind is open in your browser: http://127.0.0.1:%d\n  (if no window appeared, open this link: %s)\n  Keep this window open while you use it. Close it, or press Ctrl+C, to quit.\n\n", port, url)
	if open {
		openBrowser(url)
		startHistory() // samples for the graphs (stats.go)
		startTray(url) // an icon in the system tray (Windows, Linux); on the Mac the app itself is the menu bar icon
	}
	return http.Serve(ln, mux)
}

// quitProgram ends the program; with stop also everything it started (model, library, Hermes).
func quitProgram(stop bool) {
	if stop {
		stopAll()
	}
	if strings.HasSuffix(readTrim(runf("ui.url")), uiToken) { // only our own note, not that of a newer start
		os.Remove(runf("ui.url"))
	}
	stopTray()
	os.Exit(0)
}

func setLocation(p string) error {
	if p == "" || p == "default" {
		os.Remove(ai("data-dir"))
		dataDir = kitDir
		return nil
	}
	if !isDir(p) {
		return fmt.Errorf("that folder does not exist: %s", p)
	}
	probe := filepath.Join(p, ".pocketmind-write-test")
	if err := os.WriteFile(probe, []byte("x"), 0o644); err != nil {
		return fmt.Errorf("that folder cannot be written to: %s", p)
	}
	os.Remove(probe)
	dataDir = p
	return writeFile(ai("data-dir"), p)
}
