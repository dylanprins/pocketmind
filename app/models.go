package main

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

func (m *Model) mainFile() string { return modelPath(m.File) }

// have: is every file of this row on the drive?
func (m *Model) have() bool {
	if !exists(m.mainFile()) {
		return false
	}
	for _, p := range m.Need {
		if !exists(modelPath(p)) {
			return false
		}
	}
	return true
}

func (m *Model) missing() []FileSrc {
	var r []FileSrc
	for _, p := range m.Need {
		if !exists(modelPath(p)) {
			r = append(r, modelFiles[p])
		}
	}
	return r
}

func sumBytes(fs []FileSrc) int64 {
	var n int64
	for _, f := range fs {
		n += f.Bytes
	}
	return n
}

// fit: fits | tight | big | missing (missing = not on the drive and no download address).
func (m *Model) fit() string {
	if !m.have() && len(m.Need) == 0 {
		return "missing"
	}
	b := detectMachine().BudgetGB
	switch {
	case m.MemGB+4 <= b:
		return "fits"
	case m.MemGB < b:
		return "tight"
	}
	return "big"
}

func enginePref() string {
	switch e := readTrim(ai("engine")); e {
	case "llama", "splash", "omlx":
		return e
	}
	return "auto"
}

// resolve turns a family name into the row for this computer; other names stay as they are.
func resolve(want string) *Model {
	pref := enginePref()
	mc := detectMachine()
	var best *Model
	bs := -999
	for _, m := range models {
		if m.Fam != want {
			continue
		}
		s := 0
		if m.engine() == pref {
			s += 1000
		}
		if m.have() {
			s += 100
		}
		switch m.engine() {
		case "splash":
			s += 30
		case "omlx":
			s += 20
		default:
			s += 10
		}
		switch m.fit() {
		case "fits":
			s += 5
		case "tight":
			s += 3
		default:
			s -= 500
		}
		if mc.VRAMGB >= 20 && mc.VRAMGB <= 26 && strings.HasSuffix(m.Name, "-compact") {
			s += 2
		}
		if s > bs {
			bs, best = s, m
		}
	}
	if best != nil {
		return best
	}
	return findModel(want)
}

// families in catalog order.
func families() []string {
	var fs []string
	seen := map[string]bool{}
	for _, m := range models {
		if !seen[m.Fam] {
			seen[m.Fam] = true
			fs = append(fs, m.Fam)
		}
	}
	return fs
}

// recommended: what is on the drive comes first; else something that would be downloaded.
func recommended() *Model {
	if m := recommendedPass(true); m != nil {
		return m
	}
	return recommendedPass(false)
}
func recommendedPass(needHave bool) *Model {
	ok := func(m *Model) bool { return !needHave || m.have() }
	mc := detectMachine()
	if m := findModel("qwen4-turbo"); m != nil && m.fit() == "fits" && ok(m) {
		return m
	}
	if mc.VRAMGB >= 20 && mc.VRAMGB <= 26 {
		if m := findModel("qwen4-compact"); m != nil && (m.fit() == "fits" || m.fit() == "tight") && ok(m) {
			return m
		}
	}
	for _, m := range models {
		if m.fit() == "fits" && ok(m) {
			return m
		}
	}
	for i := len(models) - 1; i >= 0; i-- {
		if models[i].fit() == "tight" && ok(models[i]) {
			return models[i]
		}
	}
	if !needHave && len(models) > 0 {
		return models[len(models)-1]
	}
	return nil
}

// modelCtx: the context a row runs with: forced setting, else measured here, else catalog (halved when tight).
func (m *Model) ctx() int {
	if n := readInt(ai("ctx"), 0); n > 0 {
		return n
	}
	if n := readInt(ai("ctx-measured", m.Name), 0); n > 0 {
		return n
	}
	if m.fit() == "tight" {
		return m.Ctx / 2
	}
	return m.Ctx
}

// A Pack is one set of model files on the drive. Rows that read the same main file share a pack.
type Pack struct {
	ID      string
	Fam     string
	Rows    []*Model
	Engines []string
}

func packs() []*Pack {
	var ps []*Pack
	by := map[string]*Pack{}
	for _, m := range models {
		p := by[m.File]
		if p == nil {
			p = &Pack{ID: m.File, Fam: m.Fam}
			by[m.File] = p
			ps = append(ps, p)
		}
		p.Rows = append(p.Rows, m)
		t := engineTitle(m.engine())
		dup := false
		for _, e := range p.Engines {
			dup = dup || e == t
		}
		if !dup {
			p.Engines = append(p.Engines, t)
		}
	}
	return ps
}

func findPack(id string) *Pack {
	for _, p := range packs() {
		if p.ID == id {
			return p
		}
	}
	return nil
}

func (p *Pack) have() bool {
	for _, m := range p.Rows {
		if !m.have() {
			return false
		}
	}
	return true
}

func (p *Pack) missing() []FileSrc {
	seen := map[string]bool{}
	var r []FileSrc
	for _, m := range p.Rows {
		for _, f := range m.missing() {
			if !seen[f.Path] {
				seen[f.Path] = true
				r = append(r, f)
			}
		}
	}
	return r
}

// removable: the pack's files on the drive that no complete model outside the pack needs.
func (p *Pack) removable() []FileSrc {
	in := map[*Model]bool{}
	for _, m := range p.Rows {
		in[m] = true
	}
	seen := map[string]bool{}
	var r []FileSrc
	for _, m := range p.Rows {
		for _, path := range m.Need {
			if seen[path] || !exists(modelPath(path)) {
				continue
			}
			seen[path] = true
			keep := false
			for _, o := range models {
				if in[o] || !o.have() {
					continue
				}
				for _, q := range o.Need {
					if q == path {
						keep = true
					}
				}
			}
			if !keep {
				r = append(r, modelFiles[path])
			}
		}
	}
	return r
}

func (p *Pack) engineIDs() []string {
	var ids []string
	seen := map[string]bool{}
	for _, m := range p.Rows {
		if !seen[m.engine()] {
			seen[m.engine()] = true
			ids = append(ids, m.engine())
		}
	}
	return ids
}

func (p *Pack) label() string { return p.Fam + " (for " + strings.Join(p.Engines, ", ") + ")" }

func removePack(p *Pack) error {
	files := p.removable()
	leftover := false
	for _, m := range p.Rows { // what a cancelled download left behind
		for _, f := range m.missing() {
			if exists(modelPath(f.Path) + ".lock") { // being downloaded right now
				continue
			}
			if os.Remove(modelPath(f.Path)+".part") == nil {
				leftover = true
			}
		}
	}
	if len(files) == 0 && !leftover {
		return fmt.Errorf("nothing of %s is on the drive", p.label())
	}
	run := runningModel()
	for _, m := range p.Rows {
		if run != nil && run.Name == m.Name {
			stopEngine()
		}
	}
	for _, f := range files {
		os.Remove(modelPath(f.Path))
	}
	return nil
}

func speedHere(name string) string { return readTrim(ai("speed", name)) }

func sortedKeys(m map[string]bool) []string {
	var k []string
	for s := range m {
		k = append(k, s)
	}
	sort.Strings(k)
	return k
}
