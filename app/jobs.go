package main

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// A Job is long work the page shows with a progress bar: a download, an install, a model start.
type Job struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Label      string `json:"label"`
	State      string `json:"state"` // running | done | failed
	DoneBytes  int64  `json:"doneBytes"`
	TotalBytes int64  `json:"totalBytes"`
	Message    string `json:"message"`
	Target     string `json:"target"`  // what it is about: a pack id, a library id, a program id or a model family
	Started    int64  `json:"started"` // Unix milliseconds
	cancel     chan struct{}
	once       sync.Once
}

var (
	jobsMu  sync.Mutex
	jobs    []*Job
	jobSeq  int64
	jobByID = map[string]*Job{}
)

func newJob(kind, label, target string, total int64) *Job {
	j := &Job{ID: fmt.Sprintf("j%d", atomic.AddInt64(&jobSeq, 1)), Kind: kind, Label: label, Target: target, State: "running", TotalBytes: total, Started: time.Now().UnixMilli(), cancel: make(chan struct{})}
	jobsMu.Lock()
	jobs = append(jobs, j)
	jobByID[j.ID] = j
	if len(jobs) > 40 { // keep the list short: drop the oldest finished ones
		var keep []*Job
		for i, o := range jobs {
			if o.State == "running" || i >= len(jobs)-20 {
				keep = append(keep, o)
			} else {
				delete(jobByID, o.ID)
			}
		}
		jobs = keep
	}
	jobsMu.Unlock()
	return j
}

// runningJob returns the running job of that kind and target, or nil.
func runningJob(kind, target string) *Job {
	jobsMu.Lock()
	defer jobsMu.Unlock()
	for _, j := range jobs {
		if j.Kind == kind && j.Target == target && j.State == "running" {
			return j
		}
	}
	return nil
}

// stopJobs cancels the running jobs of a kind and returns how many have not ended yet.
func stopJobs(kind string) int {
	jobsMu.Lock()
	defer jobsMu.Unlock()
	n := 0
	for _, j := range jobs {
		if j.Kind == kind && j.State == "running" {
			j.stop()
			n++
		}
	}
	return n
}

func (j *Job) add(n int64)    { atomic.AddInt64(&j.DoneBytes, n) }
func (j *Job) say(msg string) { jobsMu.Lock(); j.Message = msg; jobsMu.Unlock() }

// cancelled: was this job stopped? Work that runs without a job (nil) never is.
func (j *Job) cancelled() bool {
	if j == nil {
		return false
	}
	select {
	case <-j.cancel:
		return true
	default:
		return false
	}
}
func (j *Job) stop() { j.once.Do(func() { close(j.cancel) }) }
func (j *Job) finish(err error) {
	jobsMu.Lock()
	defer jobsMu.Unlock()
	if err != nil {
		j.State, j.Message = "failed", err.Error()
	} else {
		j.State = "done"
	}
}

// JobView is what the page gets to see of a job.
type JobView struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Label      string `json:"label"`
	State      string `json:"state"`
	DoneBytes  int64  `json:"doneBytes"`
	TotalBytes int64  `json:"totalBytes"`
	Message    string `json:"message"`
	Target     string `json:"target"`
	Started    int64  `json:"started"`
}

func jobList() []JobView {
	jobsMu.Lock()
	defer jobsMu.Unlock()
	out := make([]JobView, 0, len(jobs))
	for _, j := range jobs {
		out = append(out, JobView{j.ID, j.Kind, j.Label, j.State, atomic.LoadInt64(&j.DoneBytes), atomic.LoadInt64(&j.TotalBytes), j.Message, j.Target, j.Started})
	}
	return out
}

// runJob starts fn in the background and records how it ends.
func runJob(kind, label, target string, total int64, fn func(j *Job) error) *Job {
	j := newJob(kind, label, target, total)
	go func() { j.finish(fn(j)) }()
	return j
}
