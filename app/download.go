package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var httpClient = &http.Client{Timeout: 0, Transport: &http.Transport{
	Proxy: http.ProxyFromEnvironment, ResponseHeaderTimeout: 60 * time.Second, IdleConnTimeout: 30 * time.Second}}

const userAgent = "Pocketmind/" + Version

// fetchFile downloads one file to dest, continuing a part that is already there, and checks its
// SHA-256 before it gets its final name. A damaged download is deleted.
func fetchFile(f FileSrc, dest string, j *Job) error {
	if exists(dest) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	if f.SHA == "" {
		return fmt.Errorf("%s has no checksum in the catalog, so it is not downloaded", filepath.Base(dest))
	}
	// One download per file at a time: within this program, and across programs (the page and an
	// agent's terminal can both want the same model). The second one waits, then finds the file there.
	told := false
	wait := func() error {
		if j != nil && j.cancelled() {
			return errors.New("cancelled")
		}
		if j != nil {
			j.say("waiting for another download of " + filepath.Base(dest))
		} else if !told {
			fmt.Println("  Waiting for another download of", filepath.Base(dest), "...")
			told = true
		}
		time.Sleep(time.Second)
		return nil
	}
	for {
		if _, busy := flights.LoadOrStore(dest, true); !busy {
			break
		}
		if err := wait(); err != nil {
			return err
		}
	}
	defer flights.Delete(dest)
	lock := dest + ".lock" // holds the number and start time of the program that is downloading
	for !exists(dest) {
		lf, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			fmt.Fprintf(lf, "%d %s", os.Getpid(), procStamp(os.Getpid()))
			lf.Close()
			defer os.Remove(lock)
			break
		}
		if !os.IsExist(err) {
			return err
		}
		pid, stamp, _ := strings.Cut(readTrim(lock), " ")
		n := atoiSafe(pid)
		st, serr := os.Stat(lock)
		fresh := serr == nil && time.Since(st.ModTime()) < 10*time.Second // just made, perhaps not written yet
		if !fresh && (n == os.Getpid() || !sameProc(n, stamp)) {
			// left by a program that is gone (also: on another computer, or before a restart)
			if err := os.Remove(lock); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("an old lock file is in the way and cannot be removed: %s", lock)
			}
			continue
		}
		if err := wait(); err != nil {
			return err
		}
	}
	if exists(dest) {
		return nil
	}
	part := dest + ".part"
	var lastErr error
	for try := 0; try < 6; try++ {
		if j != nil && j.cancelled() {
			return errors.New("cancelled")
		}
		if try > 0 {
			time.Sleep(3 * time.Second)
		}
		have := int64(0)
		if st, err := os.Stat(part); err == nil {
			have = st.Size()
		}
		if f.Bytes > 0 && have > f.Bytes {
			os.Remove(part)
			have = 0
		}
		if f.Bytes == 0 || have < f.Bytes {
			req, _ := http.NewRequest("GET", f.URL, nil)
			req.Header.Set("User-Agent", userAgent)
			if have > 0 {
				req.Header.Set("Range", fmt.Sprintf("bytes=%d-", have))
			}
			resp, err := httpClient.Do(req)
			if err != nil {
				lastErr = err
				continue
			}
			if resp.StatusCode == 416 { // the part is already complete
				resp.Body.Close()
			} else {
				if resp.StatusCode != 200 && resp.StatusCode != 206 {
					resp.Body.Close()
					lastErr = fmt.Errorf("the server answered %s", resp.Status)
					continue
				}
				flag := os.O_CREATE | os.O_WRONLY
				if resp.StatusCode == 206 {
					flag |= os.O_APPEND
				} else {
					flag |= os.O_TRUNC
					if j != nil && have > 0 {
						j.add(-have)
					}
					have = 0
				}
				out, err := os.OpenFile(part, flag, 0o644)
				if err != nil {
					resp.Body.Close()
					return err
				}
				err = copyProgress(out, resp.Body, j)
				out.Close()
				resp.Body.Close()
				if err != nil {
					lastErr = err
					continue
				}
			}
		}
		if j != nil {
			j.say("checking " + filepath.Base(dest))
		}
		got, err := sha256File(part)
		if err != nil {
			return err
		}
		if got != f.SHA {
			os.Remove(part)
			return fmt.Errorf("%s arrived damaged and was deleted; try again", filepath.Base(dest))
		}
		return os.Rename(part, dest)
	}
	if lastErr == nil {
		lastErr = errors.New("download failed")
	}
	return fmt.Errorf("could not download %s: %v", filepath.Base(dest), lastErr)
}

var flights sync.Map // files this program is downloading right now

func copyProgress(dst io.Writer, src io.Reader, j *Job) error {
	buf := make([]byte, 1<<20)
	for {
		if j != nil && j.cancelled() {
			return errors.New("cancelled")
		}
		n, err := src.Read(buf)
		if n > 0 {
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return werr
			}
			if j != nil {
				j.add(int64(n))
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func sha256File(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// fetchAll downloads a list of files into a base folder (paths are relative to it).
func fetchAll(files []FileSrc, base func(string) string, j *Job) error {
	need := sumBytes(files)
	for _, f := range files { // what an interrupted download already fetched needs no room again
		if st, err := os.Stat(base(f.Path) + ".part"); err == nil {
			need -= st.Size()
		}
	}
	if free := freeBytes(dataDir); free > 0 && need+2e9 > free {
		return fmt.Errorf("not enough room on the drive: %s free, %s needed", gbText(free), gbText(need))
	}
	for i, f := range files {
		// count what an earlier, interrupted download already fetched
		if st, err := os.Stat(base(f.Path) + ".part"); err == nil && j != nil {
			j.add(st.Size())
		}
		if j != nil {
			j.say(fmt.Sprintf("file %d of %d: %s", i+1, len(files), filepath.Base(f.Path)))
		}
		if err := fetchFile(f, base(f.Path), j); err != nil {
			return err
		}
	}
	if j != nil {
		j.say("")
	}
	return nil
}
