package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// A Model is one row of catalog/models.tsv: one way of packing a model, for one engine.
type Model struct {
	Name, File, MM, MTP string
	Ctx, MemGB          int
	Title, Blurb, Fam   string
	Need                []string // files it needs, as paths under models/
	Stats               *Stats
}

type Stats struct {
	Speed, Code, Know, Reas, NL, Img, Lib string
}

// A FileSrc says where one downloadable file comes from.
type FileSrc struct {
	Path, URL string
	Bytes     int64
	SHA       string
}

// A Soft is one row of catalog/software.tsv.
type Soft struct {
	ID, OS, Variant, Path, URL string
	Bytes                      int64
	SHA, Unpack, Note          string
}

var (
	models     []*Model
	modelFiles map[string]FileSrc // by path under models/
	modelOrder []string           // keys of modelFiles in file order
	libraries  []FileSrc          // Path = zim/<file>
	software   []Soft
)

func tsvRows(path string, min int) [][]string {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var rows [][]string
	for _, l := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		f := strings.Split(l, "|")
		if len(f) >= min {
			rows = append(rows, f)
		}
	}
	return rows
}

func (m *Model) engine() string {
	if strings.HasPrefix(m.File, "mlx/") {
		return "omlx"
	}
	if strings.HasPrefix(m.MTP, "splash:") {
		return "splash"
	}
	return "llama"
}

func engineTitle(e string) string {
	switch e {
	case "splash":
		return "Splash"
	case "omlx":
		return "oMLX"
	case "auto":
		return "Automatic"
	}
	return "llama.cpp"
}

func loadCatalog() {
	models, modelFiles, modelOrder, libraries, software = nil, map[string]FileSrc{}, nil, nil, nil
	for _, f := range tsvRows(kit("catalog", "model-files.tsv"), 4) {
		n, _ := strconv.ParseInt(f[2], 10, 64)
		modelFiles[f[0]] = FileSrc{f[0], f[1], n, f[3]}
		modelOrder = append(modelOrder, f[0])
	}
	for _, f := range tsvRows(kit("catalog", "libraries.tsv"), 4) {
		n, _ := strconv.ParseInt(f[2], 10, 64)
		libraries = append(libraries, FileSrc{f[0], f[1], n, f[3]})
	}
	for _, f := range tsvRows(kit("catalog", "software.tsv"), 8) {
		n, _ := strconv.ParseInt(f[5], 10, 64)
		s := Soft{ID: f[0], OS: f[1], Variant: f[2], Path: f[3], URL: f[4], Bytes: n, SHA: f[6], Unpack: f[7]}
		if len(f) > 8 {
			s.Note = f[8]
		}
		software = append(software, s)
	}
	stats := map[string]*Stats{}
	for _, f := range tsvRows(kit("catalog", "model-stats.tsv"), 8) {
		stats[f[0]] = &Stats{f[1], f[2], f[3], f[4], f[5], f[6], f[7]}
	}
	for _, f := range tsvRows(kit("catalog", "models.tsv"), 8) {
		m := &Model{Name: f[0], File: f[1], MM: f[2], MTP: f[3], Title: f[6], Blurb: f[7], Fam: f[0]}
		m.Ctx, _ = strconv.Atoi(f[4])
		m.MemGB, _ = strconv.Atoi(f[5])
		if len(f) > 8 && f[8] != "" {
			m.Fam = f[8]
		}
		// rows for engines this computer cannot run are left out, as in the scripts
		if m.engine() == "omlx" && !omlxSupported() {
			continue
		}
		if m.engine() == "splash" && !splashSupported() {
			continue
		}
		m.Stats = stats[m.Name]
		m.Need = modelNeeds(m)
		models = append(models, m)
	}
}

var splitRe = regexp.MustCompile(`^(.*)-00001-of-0\d+\.gguf$`)
var partRe = regexp.MustCompile(`-of-\d+\.gguf$`)

// modelNeeds lists every file a row needs: all parts of a split model file, whole folders for
// oMLX models and Splash draft models, the vision file and the speed-up file.
func modelNeeds(m *Model) []string {
	f, mm, mtp, stem := m.File, m.MM, m.MTP, ""
	switch {
	case mtp == "-" || mtp == "builtin":
		mtp = ""
	case strings.HasPrefix(mtp, "dflash:"):
		mtp = mtp[7:]
	case strings.HasPrefix(mtp, "splash:"):
		mtp = mtp[7:] + "/"
	}
	if mm == "-" {
		mm = ""
	}
	if strings.HasPrefix(f, "mlx/") {
		f += "/"
	} else if g := splitRe.FindStringSubmatch(f); g != nil {
		stem = g[1] + "-0"
	}
	var need []string
	for _, p := range modelOrder {
		switch {
		case p == f || (mm != "" && p == mm) || (mtp != "" && p == mtp):
			need = append(need, p)
		case strings.HasSuffix(f, "/") && strings.HasPrefix(p, f):
			need = append(need, p)
		case strings.HasSuffix(mtp, "/") && strings.HasPrefix(p, mtp):
			need = append(need, p)
		case stem != "" && strings.HasPrefix(p, stem) && partRe.MatchString(p):
			need = append(need, p)
		}
	}
	return need
}

func findModel(name string) *Model {
	for _, m := range models {
		if m.Name == name {
			return m
		}
	}
	return nil
}

func parentDir(d string) string { return filepath.Dir(d) }

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
