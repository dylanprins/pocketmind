package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"
)

// softRow finds the catalog row of a third-party program for this computer.
func softRow(id, variant string) *Soft {
	for i := range software {
		s := &software[i]
		if s.ID == id && s.OS == osName() && (variant == "" || s.Variant == variant) {
			return s
		}
	}
	return nil
}

// ensureSoft makes sure the archive of a third-party program is on the drive (downloading it from
// its maker and checking it when it is not) and returns its path.
func ensureSoft(id, variant string, j *Job) (string, error) {
	s := softRow(id, variant)
	if s == nil {
		return "", fmt.Errorf("%s is not available for this computer", id)
	}
	dest := softPath(s.Path)
	if !exists(dest) {
		if j != nil {
			atomic.AddInt64(&j.TotalBytes, s.Bytes)
			if st, err := os.Stat(dest + ".part"); err == nil { // what an interrupted download already fetched
				j.add(st.Size())
			}
			j.say("downloading " + filepath.Base(dest))
		}
		if err := fetchFile(FileSrc{Path: s.Path, URL: s.URL, Bytes: s.Bytes, SHA: s.SHA}, dest, j); err != nil {
			return "", err
		}
	}
	return dest, nil
}

// unpack extracts an archive into a folder. strip removes that many leading folders of each path.
func unpack(archive, dest string, strip int) error {
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	switch {
	case strings.HasSuffix(archive, ".zip"):
		return unzip(archive, dest, strip)
	case strings.HasSuffix(archive, ".tar.gz"), strings.HasSuffix(archive, ".tgz"):
		return untar(archive, dest, strip)
	}
	return fmt.Errorf("do not know how to unpack %s", filepath.Base(archive))
}

func safeJoin(dest, name string, strip int) (string, bool) {
	parts := strings.Split(filepath.ToSlash(name), "/")
	var keep []string
	for _, p := range parts {
		if p == "" || p == "." {
			continue
		}
		if p == ".." {
			return "", false
		}
		keep = append(keep, p)
	}
	if len(keep) <= strip {
		return "", false
	}
	return filepath.Join(append([]string{dest}, keep[strip:]...)...), true
}

func untar(archive, dest string, strip int) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		p, ok := safeJoin(dest, h.Name, strip)
		if !ok {
			continue
		}
		switch h.Typeflag {
		case tar.TypeDir:
			os.MkdirAll(p, 0o755)
		case tar.TypeReg:
			os.MkdirAll(filepath.Dir(p), 0o755)
			out, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(h.Mode)&0o777|0o600)
			if err != nil {
				return err
			}
			_, err = io.Copy(out, tr)
			out.Close()
			if err != nil {
				return err
			}
		case tar.TypeSymlink:
			if filepath.IsAbs(h.Linkname) || strings.Contains(h.Linkname, "..") && !strings.HasPrefix(filepath.Clean(filepath.Join(filepath.Dir(p), h.Linkname)), filepath.Clean(dest)) {
				continue
			}
			os.MkdirAll(filepath.Dir(p), 0o755)
			os.Remove(p)
			os.Symlink(h.Linkname, p)
		}
	}
}

func unzip(archive, dest string, strip int) error {
	zr, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, zf := range zr.File {
		p, ok := safeJoin(dest, zf.Name, strip)
		if !ok {
			continue
		}
		if zf.FileInfo().IsDir() {
			os.MkdirAll(p, 0o755)
			continue
		}
		os.MkdirAll(filepath.Dir(p), 0o755)
		in, err := zf.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, zf.Mode()&0o777|0o600)
		if err != nil {
			in.Close()
			return err
		}
		_, err = io.Copy(out, in)
		out.Close()
		in.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	os.MkdirAll(filepath.Dir(dst), 0o755)
	part := dst + ".part" // the final name appears only when the whole file is there
	out, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(part)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(part)
		return err
	}
	return os.Rename(part, dst)
}

// unpackWhole unpacks an archive beside its place and moves the result there whole, so a
// broken-off unpack never counts as installed.
func unpackWhole(archive, dest string, strip int) error {
	fresh := dest + ".new"
	os.RemoveAll(fresh)
	if err := unpack(archive, fresh, strip); err != nil {
		os.RemoveAll(fresh)
		return err
	}
	os.RemoveAll(dest)
	for try := 0; ; try++ { // Windows may hold fresh files for a moment while it scans them
		err := os.Rename(fresh, dest)
		if err == nil {
			return nil
		}
		if try == 5 {
			os.RemoveAll(fresh)
			return err
		}
		time.Sleep(time.Second)
	}
}

// copyTree copies a folder with everything in it (not the "._name" companion files of a Mac).
func copyTree(src, dst string) error {
	return filepath.Walk(src, func(p string, st os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if strings.HasPrefix(st.Name(), "._") || st.Name() == ".DS_Store" {
			return nil
		}
		switch {
		case st.IsDir():
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		case st.Mode().IsRegular():
			return copyFile(p, filepath.Join(dst, rel), st.Mode().Perm()|0o600)
		}
		return nil // links and other special files are not taken along
	})
}

// unquarantine: a Mac marks downloaded programs; remove the mark from what the kit installed itself.
func unquarantine(path string) {
	if runtime.GOOS == "darwin" {
		exec.Command("xattr", "-dr", "com.apple.quarantine", path).Run()
	}
}

// ---- the programs the kit installs on this computer ----

func llamaBin() string  { return ai("bin", exeName("llama-server")) }
func kiwixBin() string  { return ai("bin", exeName("kiwix-serve")) }
func claudeBin() string { return ai("bin", exeName("claude")) }
func piBin() string     { return ai("pi", exeName("pi")) }

// installLlama fetches and unpacks the llama.cpp build for this computer.
func installLlama(j *Job) error {
	if exists(llamaBin()) && readTrim(ai("run", "llama.variant")) == llamaVariant() {
		return nil
	}
	v := llamaVariant()
	a, err := ensureSoft("llama", v, j)
	if err != nil {
		return err
	}
	if j != nil {
		j.say("unpacking the engine")
	}
	// the archives hold one top folder (Mac, Linux) or none (Windows): flatten into bin/
	strip := 1
	if runtime.GOOS == "windows" {
		strip = 0
	}
	if err := unpack(a, ai("bin"), strip); err != nil {
		return err
	}
	if v == "cuda" {
		c, err := ensureSoft("llama-cudart", "cuda", j)
		if err != nil {
			return err
		}
		if err := unpack(c, ai("bin"), strip); err != nil {
			return err
		}
	}
	needLibgomp(j)
	unquarantine(ai("bin"))
	if !exists(llamaBin()) {
		return fmt.Errorf("the engine did not unpack as expected")
	}
	return writeFile(ai("run", "llama.variant"), v)
}

// needLibgomp fetches libgomp on a Linux that has none (checked every start: it is cheap).
func needLibgomp(j *Job) {
	if runtime.GOOS != "linux" || exists(ai("bin", "libgomp.so.1")) {
		return
	}
	if exec.Command("sh", "-c", "ldconfig -p 2>/dev/null | grep -q 'libgomp\\.so\\.1'").Run() == nil {
		return
	}
	installLibgomp(j)
}

// installLibgomp: llama.cpp for Linux needs the system library libgomp; a bare system lacks it.
// It comes from Ubuntu's own package and is unpacked with the system's dpkg-deb when that exists.
func installLibgomp(j *Job) {
	deb, err := ensureSoft("libgomp", "", j)
	if err != nil {
		return
	}
	tmp, err := os.MkdirTemp("", "pm-gomp")
	if err != nil {
		return
	}
	defer os.RemoveAll(tmp)
	if exec.Command("dpkg-deb", "-x", deb, tmp).Run() != nil {
		return
	}
	filepath.Walk(tmp, func(p string, st os.FileInfo, err error) error {
		if err == nil && !st.IsDir() && strings.HasPrefix(filepath.Base(p), "libgomp.so.1") && st.Size() > 10000 {
			copyFile(p, ai("bin", "libgomp.so.1"), 0o644)
		}
		return nil
	})
}

func installKiwix(j *Job) error {
	if exists(kiwixBin()) {
		return nil
	}
	a, err := ensureSoft("kiwix", "", j)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "pm-kiwix")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := unpack(a, tmp, 1); err != nil {
		return err
	}
	es, _ := os.ReadDir(tmp)
	for _, e := range es { // the programs, and on Windows the libraries they need beside them
		if !e.IsDir() {
			if err := copyFile(filepath.Join(tmp, e.Name()), ai("bin", e.Name()), 0o755); err != nil {
				return err
			}
		}
	}
	unquarantine(ai("bin"))
	if !exists(kiwixBin()) {
		return fmt.Errorf("the library server did not unpack as expected")
	}
	return nil
}

func installClaude(j *Job) error {
	if exists(claudeBin()) {
		return nil
	}
	a, err := ensureSoft("claude", "", j)
	if err != nil {
		return err
	}
	if err := copyFile(a, claudeBin(), 0o755); err != nil {
		return err
	}
	unquarantine(claudeBin())
	return nil
}

func installPi(j *Job) error {
	if exists(piBin()) {
		return nil
	}
	a, err := ensureSoft("pi", "", j)
	if err != nil {
		return err
	}
	strip := 1 // the Mac and Linux archives hold a top folder "pi"; the Windows zip does not
	if runtime.GOOS == "windows" {
		strip = 0
	}
	if err := unpackWhole(a, ai("pi"), strip); err != nil {
		return err
	}
	unquarantine(ai("pi"))
	if !exists(piBin()) {
		return fmt.Errorf("Pi did not unpack as expected")
	}
	return nil
}

// installPiTools: Pi finds files with fd and searches text with ripgrep. It would fetch them itself;
// the kit does it instead, from the catalog (checked), into <home>/pocketmind/tools, which Pi gets on
// its PATH. When they cannot be fetched (no internet), Pi works without them.
func installPiTools(j *Job) {
	for id, bin := range map[string]string{"fd": "fd", "ripgrep": "rg"} {
		dest := ai("tools", exeName(bin))
		if exists(dest) {
			continue
		}
		a, err := ensureSoft(id, "", j)
		if err != nil {
			continue
		}
		tmp, err := os.MkdirTemp("", "pm-tool")
		if err != nil {
			continue
		}
		if unpack(a, tmp, 0) == nil {
			filepath.Walk(tmp, func(p string, st os.FileInfo, err error) error {
				if err == nil && !st.IsDir() && st.Name() == exeName(bin) {
					copyFile(p, dest, 0o755)
				}
				return nil
			})
		}
		os.RemoveAll(tmp)
		unquarantine(dest)
	}
}
