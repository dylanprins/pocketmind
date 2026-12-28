package main

import (
	"bufio"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

// `pocketmind menu`: the same things the page offers, as a full-screen text menu in the terminal.

const (
	cR  = "\033[0m"
	cB  = "\033[1m"
	cAc = "\033[38;5;209m"
	cGr = "\033[38;5;114m"
	cGy = "\033[38;5;245m"
)

type mItem struct{ id, label, tag, desc string }

var tuiIn *bufio.Reader

func tuiEnter() { ttyRaw(); fmt.Print("\033[?1049h\033[2J\033[H\033[?25l") }
func tuiLeave() { fmt.Print("\033[?25h\033[?1049l"); ttyRestore() }

// readKey returns up, down, left, right, enter, esc or the character.
func readKey() string {
	b, err := tuiIn.ReadByte()
	if err != nil {
		return "esc"
	}
	switch b {
	case 0x03: // Ctrl+C arrives as a key here
		return "q"
	case '\r', '\n':
		return "enter"
	case 0x1b:
		// an arrow key sends ESC [ A..D right away; a lone ESC sends nothing more
		if tuiIn.Buffered() == 0 {
			time.Sleep(15 * time.Millisecond) // the rest of an arrow key follows at once
			// (a bufio reader fills its buffer on the next read; a lone Esc leaves nothing to read)
		}
		if tuiIn.Buffered() == 0 && !stdinReady() {
			return "esc"
		}
		c, _ := tuiIn.ReadByte()
		if c == '[' || c == 'O' {
			d, _ := tuiIn.ReadByte()
			switch d {
			case 'A':
				return "up"
			case 'B':
				return "down"
			case 'C':
				return "right"
			case 'D':
				return "left"
			}
			return "none"
		}
		return "esc"
	}
	return string(rune(b))
}

func tuiHeader() string {
	mc := detectMachine()
	var m [6]string
	if ttyUnicode() {
		m = [6]string{"██ " + cAc + "▄████▄" + cR + " ██", "██ " + cAc + "██████" + cR + " ██", "██▄" + cAc + "▀████▀" + cR + "▄██", "████▄▄▄▄████", " ██████████ ", "  ▀▀████▀▀  "}
	} else {
		m = [6]string{"## " + cAc + ".oooo." + cR + " ##", "## " + cAc + "oooooo" + cR + " ##", "##." + cAc + " 'oo' " + cR + ".##", "####....####", " ########## ", "  '######'  "}
	}
	model := cGy + "○ stopped" + cR
	switch modelState() {
	case "ready":
		model = cGr + "●" + cR + " " + cB + readTrim(runf("llama.model")) + cR + " running"
	case "loading":
		model = cAc + "◐ " + readTrim(runf("llama.model")) + " loading" + cR
	}
	mode := "normal " + cGy + "· web search on" + cR
	if isOffline() {
		mode = cAc + "offline" + cR + cGy + " · library " + map[bool]string{true: "on", false: "stopped"}[kiwixState() == "ready"] + cR
	}
	t := [6]string{cB + "pocketmind" + cR + "  " + cGy + "your own AI, wherever you plug in" + cR,
		cGy + "Computer" + cR + "   " + mc.line(), cGy + "AI model" + cR + "   " + model, cGy + "Mode" + cR + "       " + mode,
		cGy + "Engine" + cR + "     " + engineTitle(enginePref()), cGy + "Drive" + cR + "      " + dataDir + cGy + fmt.Sprintf(" · %d GB free", int(gb(freeBytes(dataDir)))) + cR}
	var b strings.Builder
	b.WriteString("\033[K\n")
	for i := 0; i < 6; i++ {
		b.WriteString("    " + m[i] + "    " + t[i] + "\033[K\n")
	}
	return b.String()
}

func wrap(s string, w int) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(s) {
		if line != "" && len(line)+1+len(word) > w {
			lines = append(lines, line)
			line = ""
		}
		if line != "" {
			line += " "
		}
		line += word
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

// menu shows a list and returns the id of the chosen line ("" = back).
func menu(title string, items []mItem, pos *int) string {
	if *pos >= len(items) {
		*pos = 0
	}
	lw := 0
	for _, it := range items {
		if len(it.label) > lw {
			lw = len(it.label)
		}
	}
	for {
		rows, cols := ttySize()
		vis := rows - 17
		if vis < 5 {
			vis = 5
		}
		top := 0
		if len(items) > vis {
			top = *pos - vis/2
			if top < 0 {
				top = 0
			}
			if top+vis > len(items) {
				top = len(items) - vis
			}
		}
		end := top + vis
		if end > len(items) {
			end = len(items)
		}
		var b strings.Builder
		b.WriteString("\033[H" + tuiHeader() + "\033[K\n   " + cB + title + cR + "\033[K\n\033[K\n")
		if top > 0 {
			fmt.Fprintf(&b, "     %s... %d more above%s\033[K\n", cGy, top, cR)
		}
		for i := top; i < end; i++ {
			num := " "
			if i < 9 {
				num = fmt.Sprint(i + 1)
			}
			if i == *pos {
				fmt.Fprintf(&b, "   %s>%s %s%s%s  %s%s%-*s%s  %s\033[K\n", cAc, cR, cGy, num, cR, cB, cAc, lw, items[i].label, cR, items[i].tag)
			} else {
				fmt.Fprintf(&b, "     %s%s%s  %-*s  %s\033[K\n", cGy, num, cR, lw, items[i].label, items[i].tag)
			}
		}
		if end < len(items) {
			fmt.Fprintf(&b, "     %s... %d more below%s\033[K\n", cGy, len(items)-end, cR)
		}
		b.WriteString("\033[K\n")
		w := cols - 6
		if w > 78 {
			w = 78
		}
		for _, l := range wrap(items[*pos].desc, w) {
			b.WriteString("   " + cGy + l + cR + "\033[K\n")
		}
		b.WriteString("\033[K\n   " + cGy + "up/down move · enter choose · number = shortcut · q back" + cR + "\033[K\n\033[J")
		fmt.Print(b.String())
		switch k := readKey(); k {
		case "up", "k":
			*pos = (*pos - 1 + len(items)) % len(items)
		case "down", "j":
			*pos = (*pos + 1) % len(items)
		case "enter", "right":
			return items[*pos].id
		case "q", "Q", "esc", "left":
			return ""
		default:
			if len(k) == 1 && k[0] >= '1' && k[0] <= '9' && int(k[0]-'0') <= len(items) {
				*pos = int(k[0] - '1')
				return items[*pos].id
			}
		}
	}
}

// outside runs something in the normal terminal, then waits for a key (unless quick).
func outside(quick bool, fn func()) {
	tuiLeave()
	fmt.Println()
	fn()
	if !quick {
		fmt.Print("\n  " + cGy + "Press Enter to go back to the menu" + cR)
		bufio.NewReader(os.Stdin).ReadString('\n')
	}
	tuiIn = bufio.NewReader(os.Stdin)
	tuiEnter()
}

func report(err error) {
	if err != nil {
		fmt.Println("  ✗ " + err.Error())
	}
}

func fitTag(m *Model) string {
	switch m.fit() {
	case "fits":
		return cGr + "● fits" + cR
	case "tight":
		return cAc + "◐ tight" + cR
	case "big":
		return cGy + "○ too big" + cR
	}
	return cGy + "not on the drive" + cR
}

func tuiPickModel(title string) *Model {
	var items []mItem
	rec, run := recommended(), runningModel()
	pos := 0
	for i, fam := range families() {
		m := resolve(fam)
		tag := fmt.Sprintf("%-26s %s%2d GB%s  %s", m.Title, cGy, m.MemGB, cR, fitTag(m))
		if !m.have() && m.fit() != "missing" {
			tag += fmt.Sprintf("  %sdownload %.1f GB%s", cGy, gb(sumBytes(m.missing())), cR)
		}
		if rec != nil && rec.Fam == fam {
			tag += "  " + cAc + "★ recommended" + cR
			if run == nil {
				pos = i
			}
		}
		if run != nil && run.Fam == fam {
			tag += "  " + cGr + "running" + cR
			pos = i
		}
		sp := speedHere(m.Name)
		desc := m.Blurb + " Engine here: " + engineTitle(m.engine()) + ". Context: " + ctxK(m.ctx()) + "."
		if sp != "" {
			desc += " Speed here: " + sp + " tokens a second."
		}
		items = append(items, mItem{fam, fam, tag, desc})
	}
	id := menu(title, items, &pos)
	if id == "" {
		return nil
	}
	return resolve(id)
}

func tuiStart(m *Model) {
	outside(true, func() {
		if !m.have() {
			fmt.Printf("  %s is not on the drive yet: %s to download.\n", m.Fam, gbText(sumBytes(m.missing())))
			if !askYes("Download it now?") {
				return
			}
		}
		if err := follow(startModelJob(m.Fam)); err != nil {
			report(err)
			fmt.Print("\n  Press Enter ")
			bufio.NewReader(os.Stdin).ReadString('\n')
		}
	})
}

func tuiNeedModel() bool {
	if modelState() != "off" {
		return true
	}
	m := tuiPickModel("Which model?")
	if m == nil {
		return false
	}
	tuiStart(m)
	return modelState() != "off"
}

func tuiDrive() {
	pos := 0
	for {
		var items []mItem
		ps := packs()
		for i, p := range ps {
			tag := fmt.Sprintf("%-18s ", strings.Join(p.Engines, ", "))
			if p.have() {
				tag += cGr + "● on the drive" + cR + cGy + fmt.Sprintf(" · %.1f GB", gb(sumBytes(p.removable()))) + cR
			} else {
				tag += cGy + fmt.Sprintf("○ not on the drive · %.1f GB to download", gb(sumBytes(p.missing()))) + cR
			}
			items = append(items, mItem{fmt.Sprint(i), p.Fam, tag, p.label() + ". Enter: download it when it is not on the drive, or remove it to free space."})
		}
		id := menu("Models on the drive   (name, engines that use it, where it is)", items, &pos)
		if id == "" {
			return
		}
		var i int
		fmt.Sscan(id, &i)
		p := ps[i]
		outside(false, func() {
			if !p.have() {
				files := p.missing()
				fmt.Printf("  %s: %s to download.\n", p.label(), gbText(sumBytes(files)))
				if askYes("Download it now?") {
					report(follow(runJob("model", p.label(), p.ID, sumBytes(files), func(j *Job) error { return fetchAll(files, modelPath, j) })))
				}
				return
			}
			fmt.Printf("  Removing %s frees %s. It can be downloaded again.\n", p.label(), gbText(sumBytes(p.removable())))
			if askYes("Delete these files?") {
				err := removePack(p)
				report(err)
			}
		})
	}
}

func tuiLibraries() {
	pos := 0
	for {
		var items []mItem
		for _, l := range libraries {
			tag := cGy + fmt.Sprintf("○ not on the drive · %.1f GB to download", gb(l.Bytes)) + cR
			if libFile(l) != "" {
				tag = cGr + "● on the drive" + cR + cGy + fmt.Sprintf(" · %.1f GB", gb(l.Bytes)) + cR
			}
			n := libName(l)
			if len(n) > 46 {
				n = n[:46]
			}
			items = append(items, mItem{l.Path, n, tag, "From the Kiwix project. Enter downloads it, or removes it when it is on the drive. Libraries are used in offline mode."})
		}
		id := menu("Libraries on the drive", items, &pos)
		if id == "" {
			return
		}
		l := *findLibrary(id)
		outside(false, func() {
			if libFile(l) == "" {
				if askYes(fmt.Sprintf("Download %s (%s)?", libName(l), gbText(l.Bytes))) {
					report(follow(downloadLibrary(l)))
				}
				return
			}
			if askYes(fmt.Sprintf("Remove %s (frees %s)?", libName(l), gbText(l.Bytes))) {
				if err := removeLibrary(l); err != nil {
					report(err)
				}
			}
		})
	}
}

func cmdMenu() int {
	tuiIn = bufio.NewReader(os.Stdin)
	tuiEnter()
	defer tuiLeave()
	stop := make(chan os.Signal, 1) // closed from outside (kill, a closing window): give the terminal back first
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() { <-stop; tuiLeave(); os.Exit(130) }()
	pos := 0
	for {
		st := modelState()
		var items []mItem
		if st == "off" {
			rec := ""
			if r := recommended(); r != nil {
				rec = r.Fam
			}
			items = append(items, mItem{"start", "Start a model", cGy + "recommended here: " + rec + cR, "Pick a model and load it. What is not on the drive yet is downloaded first."})
		} else {
			items = append(items, mItem{"start", "Switch model", cGy + "now: " + readTrim(runf("llama.model")) + cR, "Stop the current model and load another one."})
		}
		items = append(items,
			mItem{"page", "Open the app page", cGy + "chat, models, downloads in the browser" + cR, "Opens Pocketmind's page in your browser: the chat with tools and files, and everything else with buttons."},
			mItem{"hchat", "Hermes chat", cGy + "chat window with a full agent behind it" + cR, "Hermes Agent (Nous Research) in your browser. Needs a model with 64K context. Installed from its makers the first time."},
			mItem{"hterm", "Hermes terminal", cGy + "the same Hermes agent, here" + cR, "Hermes Agent in this terminal."},
			mItem{"claude", "Claude Code", cGy + "agent: answers, coding, web search" + cR, "Claude Code on the local model, in a workspace folder. No account."},
			mItem{"pi", "Pi", cGy + "small, fast agent" + cR, "Pi (pi.dev): short instructions, quick answers, good with small models. It does not ask before running commands."},
			mItem{"library", "Library", cGy + "read the offline library in the browser" + cR, "Starts the library server and opens it: Wikipedia, medical, veterinary, survival and more, without the AI."})
		if st != "off" || kiwixState() == "ready" || hermesRunning() {
			items = append(items, mItem{"stop", "Stop everything", cGy + "frees the memory" + cR, "Stops the model, the library server and Hermes."})
		}
		off := "off: agents can search the web"
		if isOffline() {
			off = cAc + "on" + cR + cGy + ": agents use the offline library, no internet"
		}
		items = append(items,
			mItem{"offline", "Offline mode", cGy + off + cR, "Offline mode: no internet needed; the agents and the chat use the offline library on the drive. Enter switches it."},
			mItem{"engine", "Engine", cGy + engineTitle(enginePref()) + cR, "Which engine runs the models: automatic (the fastest this computer can use), llama.cpp, Splash or oMLX."},
			mItem{"drive", "Models on the drive", "", "Download a model that is not on the drive, or remove one to free space."},
			mItem{"libs", "Libraries on the drive", "", "The offline library archives: download or remove each one."},
			mItem{"measure", "Measure context", "", "Find the largest context (how much text the model keeps in mind) this computer can give one model. Starts that model twice."},
			mItem{"where", "Download location", cGy + dataDir + cR, "Where models and libraries are kept. Enter opens this computer's folder window."},
			mItem{"quit", "Quit", "", "Leave the menu."})
		switch menu("What do you want to do?", items, &pos) {
		case "start":
			if m := tuiPickModel("Which model?"); m != nil {
				tuiStart(m)
			}
		case "page":
			outside(true, func() { run([]string{"app"}) })
		case "claude":
			if tuiNeedModel() {
				outside(true, func() { report(runClaude("", "", nil)) })
			}
		case "pi":
			if tuiNeedModel() {
				outside(true, func() { report(runPi("", nil)) })
			}
		case "hterm":
			if tuiNeedModel() {
				outside(true, func() { run([]string{"agent", "hermes"}) })
			}
		case "hchat":
			if tuiNeedModel() {
				outside(false, func() { run([]string{"hermes", "chat"}) })
			}
		case "library":
			outside(false, func() {
				if err := startKiwix(nil); err != nil {
					report(err)
					return
				}
				openBrowser(fmt.Sprintf("http://127.0.0.1:%d", portKiwix))
				fmt.Printf("  ✓ The library is open at http://127.0.0.1:%d\n", portKiwix)
			})
		case "stop":
			stopAll()
		case "offline":
			setOffline(!isOffline())
			if isOffline() && modelState() != "off" {
				outside(true, func() { report(startKiwix(nil)) })
			}
		case "engine":
			p := 0
			var es []mItem
			for _, e := range enginesView() {
				tag := ""
				if e["chosen"].(bool) {
					tag = cAc + "chosen" + cR
				}
				if !e["supported"].(bool) {
					tag = cGy + "not for this computer" + cR
				}
				es = append(es, mItem{e["id"].(string), e["title"].(string), tag, e["note"].(string)})
			}
			if id := menu("Engine", es, &p); id != "" {
				writeFile(ai("engine"), id)
				if run := runningModel(); run != nil {
					if want := resolve(run.Fam); want != nil && want.Name != run.Name {
						tuiStart(want)
					}
				}
			}
		case "drive":
			tuiDrive()
		case "libs":
			tuiLibraries()
		case "measure":
			if m := tuiPickModel("Measure the context size for which model?"); m != nil {
				outside(false, func() { run([]string{"context", m.Fam}) })
			}
		case "where":
			outside(false, func() { run([]string{"location", "pick"}) })
		case "quit", "":
			if modelState() != "off" || kiwixState() == "ready" {
				tuiLeave()
				fmt.Println()
				if askYes("The AI is still running and using memory. Stop it?") {
					stopAll()
					fmt.Println("  ✓ Stopped.")
				}
				time.Sleep(200 * time.Millisecond)
				ttyRaw()
				fmt.Print("\033[?1049h")
			}
			return 0
		}
	}
}
