package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// Version of the program. Shown in the page and by `pocketmind version`.
const Version = "0.3.0"

// Ports: the engines keep the numbers the scripts used.
const (
	portLlama  = 8080
	portOMLX   = 8012
	portSplash = 8013
	portKiwix  = 8090
	portHermes = 9133
	portUI     = 7777
)

var (
	kitDir  string // the folder Pocketmind lives in (the stick or drive)
	aiDir   string // per-computer folder: <home>/pocketmind
	dataDir string // where big downloads go (kitDir unless the user chose another folder)
	ownDir  string // what the user builds up and takes along: agents' memory, sessions, settings, the work folder (kitDir/home)
)

func initPaths() {
	kitDir = os.Getenv("POCKETMIND_KIT")
	if kitDir == "" {
		exe, err := os.Executable()
		if err == nil {
			if r, err2 := filepath.EvalSymlinks(exe); err2 == nil {
				exe = r
			}
			d := filepath.Dir(exe)
			if filepath.Base(d) == "bin" {
				d = filepath.Dir(d)
			} else if i := strings.Index(d, ".app/Contents/MacOS"); i > 0 { // inside the Mac app: the kit is the folder the app is in
				d = filepath.Dir(d[:i+4])
			}
			kitDir = d
		}
	}
	if _, err := os.Stat(filepath.Join(kitDir, "catalog")); err != nil {
		// started from the source folder with `go run`, or from somewhere unusual: look upward
		wd, _ := os.Getwd()
		for d := wd; d != filepath.Dir(d); d = filepath.Dir(d) {
			if _, err := os.Stat(filepath.Join(d, "catalog", "models.tsv")); err == nil {
				kitDir = d
				break
			}
		}
	}
	home, _ := os.UserHomeDir()
	aiDir = os.Getenv("POCKETMIND_HOME")
	if aiDir == "" {
		aiDir = filepath.Join(home, "pocketmind")
	}
	for _, d := range []string{"bin", "run", "logs", "speed"} {
		os.MkdirAll(filepath.Join(aiDir, d), 0o755)
	}
	for _, d := range []string{"run", "logs"} { // the session key is in there: this user only
		os.Chmod(filepath.Join(aiDir, d), 0o700)
	}
	dataDir = kitDir
	if b, err := os.ReadFile(filepath.Join(aiDir, "data-dir")); err == nil {
		if p := strings.TrimSpace(string(b)); p != "" && isDir(p) {
			dataDir = p
		}
	}

	// What belongs to the user travels with the drive: KIT/home. When the drive cannot be written
	// (read-only stick), it stays on this computer.
	ownDir = filepath.Join(kitDir, "home")
	if os.MkdirAll(ownDir, 0o755) != nil || os.WriteFile(filepath.Join(ownDir, ".write-test"), nil, 0o644) != nil {
		ownDir = aiDir
	} else {
		os.Remove(filepath.Join(ownDir, ".write-test"))
		for _, d := range []string{"claude-config", "pi-agent", "workspace"} { // from before 0.2: they lived per computer
			old, now := filepath.Join(aiDir, d), filepath.Join(ownDir, d)
			if isDir(old) && !exists(now) {
				if copyTree(old, now+".moving") == nil && os.Rename(now+".moving", now) == nil {
					os.RemoveAll(old)
				} else {
					os.RemoveAll(now + ".moving")
				}
			}
		}
	}
}

func own(parts ...string) string  { return filepath.Join(append([]string{ownDir}, parts...)...) }
func ai(parts ...string) string   { return filepath.Join(append([]string{aiDir}, parts...)...) }
func kit(parts ...string) string  { return filepath.Join(append([]string{kitDir}, parts...)...) }
func data(parts ...string) string { return filepath.Join(append([]string{dataDir}, parts...)...) }

// modelPath turns a catalog path ("qwen4-compact/x.gguf") into a file on this computer.
func modelPath(rel string) string { return data("models", filepath.FromSlash(rel)) }
func libPath(rel string) string   { return data("knowledge", filepath.FromSlash(rel)) }
func softPath(rel string) string  { return data("software", filepath.FromSlash(rel)) }

func exists(p string) bool { _, err := os.Stat(p); return err == nil }
func isDir(p string) bool  { st, err := os.Stat(p); return err == nil && st.IsDir() }

func readTrim(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
func writeFile(p, s string) error {
	os.MkdirAll(filepath.Dir(p), 0o755)
	return os.WriteFile(p, []byte(s), 0o644)
}
func readInt(p string, def int) int {
	if n, err := strconv.Atoi(readTrim(p)); err == nil {
		return n
	}
	return def
}

// exeName adds .exe on Windows.
func exeName(n string) string {
	if runtime.GOOS == "windows" {
		return n + ".exe"
	}
	return n
}

func gb(bytes int64) float64 { return float64(bytes) / 1e9 }
func gbText(bytes int64) string {
	return fmt.Sprintf("%.1f GB", gb(bytes))
}

// osName is the name the catalog uses for this system.
func osName() string {
	switch runtime.GOOS {
	case "darwin":
		return "mac"
	case "windows":
		return "windows"
	default:
		return "linux"
	}
}

// globClean lists files matching a pattern, without the "._name" companion files a Mac leaves on such drives.
func globClean(pattern string) []string {
	es, _ := filepath.Glob(pattern)
	var out []string
	for _, e := range es {
		if !strings.HasPrefix(filepath.Base(e), "._") {
			out = append(out, e)
		}
	}
	return out
}

// cliPath is the program to run in a terminal. On Windows the clickable Pocketmind.exe has no
// console of its own, so agents and tools use the console program in bin/.
func cliPath() string {
	name := map[string]string{"darwin": "pocketmind-mac", "windows": "pocketmind.exe"}[runtime.GOOS]
	if name == "" {
		name = "pocketmind-linux"
	}
	if p := kit("bin", name); exists(p) {
		return p
	}
	p, err := os.Executable()
	if err != nil {
		return os.Args[0]
	}
	return p
}
