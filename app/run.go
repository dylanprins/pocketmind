package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// runLogged runs a program, waits for it, appends its output to a log file and returns the output.
func runLogged(log string, env []string, name string, args ...string) (string, error) {
	return runLive(log, env, nil, nil, name, args...)
}

const (
	keepOutput = 64 << 10 // how much of a program's output runLive returns
	keepLine   = 4096     // how much of one printed line is handed on
)

// runLive runs a program and waits for it. Its output goes to the log file as it comes, and each
// line it prints (lines end at \n or \r; empty ones are skipped) is handed to line, when line is not
// nil. When stop is closed the program and everything it started are ended. It returns the whole
// output, capped at its last 64 KB.
func runLive(log string, env []string, stop <-chan struct{}, line func(string), name string, args ...string) (string, error) {
	c := exec.Command(name, args...)
	if env != nil {
		c.Env = env
	}
	if stop != nil {
		ownGroup(c)
	} else {
		hideWindow(c) // stays in the terminal's group, so Ctrl+C there also ends the program
	}
	r, w, err := os.Pipe()
	if err != nil {
		return "", err
	}
	c.Stdout, c.Stderr = w, w
	err = c.Start()
	w.Close()
	if err != nil {
		r.Close()
		return "", err
	}
	exited := make(chan error, 1)
	go func() { exited <- c.Wait() }()

	// The reader goes on until nobody holds the output open, also after runLive returned: a program
	// left running in the background is then never stuck on a full pipe.
	pipe, returned := make(chan []byte), make(chan struct{})
	defer close(returned)
	go func() {
		defer r.Close()
		defer close(pipe)
		for {
			b := make([]byte, 32<<10)
			n, err := r.Read(b)
			if n > 0 {
				select {
				case pipe <- b[:n]:
				case <-returned:
				}
			}
			if err != nil {
				return
			}
		}
	}()

	logf, lerr := os.OpenFile(log, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if lerr == nil {
		defer logf.Close()
	}
	var tail, cur []byte
	endLine := func() {
		if line != nil && len(cur) > 0 {
			line(string(cur))
		}
		cur = cur[:0]
	}
	chunks := pipe // nil once no more output is taken
	var late <-chan time.Time
	var killed chan struct{}
	for running := true; running || chunks != nil; {
		select {
		case b, ok := <-chunks:
			if !ok {
				chunks = nil
				continue
			}
			if lerr == nil {
				logf.Write(b)
			}
			if tail = append(tail, b...); len(tail) > keepOutput {
				tail = tail[len(tail)-keepOutput:]
			}
			for _, ch := range b {
				if ch == '\n' || ch == '\r' {
					endLine()
				} else if len(cur) < keepLine {
					cur = append(cur, ch)
				}
			}
		case err = <-exited:
			running, stop = false, nil
			late = time.After(2 * time.Second) // for what is still in the pipe
		case <-late:
			chunks = nil
		case <-stop:
			stop = nil
			if len(exited) > 0 { // it has ended by itself already
				continue
			}
			killed = make(chan struct{})
			go func() { killTree(c.Process.Pid); close(killed) }()
		}
	}
	endLine()
	if killed != nil {
		<-killed
		err = errors.New("cancelled")
	}
	return string(tail), err
}

// Escape codes: colours and cursor moves, window titles, and the short ones.
var escapeRe = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(\x07|\x1b\\)?|\x1b[ -/]*[0-~]`)

// plainLine makes a printed line plain text: no escape codes, trimmed, at most 160 characters, and
// "" when it holds no letter or digit (a bar or a rule).
func plainLine(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return ' '
		case unicode.IsControl(r), r == unicode.ReplacementChar:
			return -1
		}
		return r
	}, escapeRe.ReplaceAllString(s, ""))
	if strings.IndexFunc(s, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) < 0 {
		return ""
	}
	return fmt.Sprintf("%.160s", strings.TrimSpace(s))
}
