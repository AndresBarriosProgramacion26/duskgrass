//go:build windows

package main

// Take back a whole job. Every change a multi-step ask makes carries the job's name, and one press takes them all
// back, newest first. Whatever was changed again since is left as it is and named.

import (
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"sync/atomic"
	"time"
)

var (
	jobNow    atomic.Value  // the name of the job whose step is running, or ""
	changeSeq atomic.Uint64 // the order of changes, of files and of everything else
	errMoved  = errors.New("It was changed again since, so it is left as it is")
)

func inJob() string { s, _ := jobNow.Load().(string); return s }

// newJob names a job so that a restart can't give the same name twice.
func newJob() string { return "job-" + strconv.FormatInt(time.Now().UnixNano(), 36) }

type jobChange struct {
	seq  uint64
	what string
	back func() error
}

// jobChanges are what can still be taken back of one job, newest first.
func jobChanges(job string) (l []jobChange) {
	if job == "" {
		return nil
	}
	steps.Lock()
	for _, s := range steps.list {
		if s.job == job {
			id, name := s.id, s.words()
			if len(s.list) > 0 && s.list[0].to != "" {
				name += " (" + filepath.Base(s.list[0].to) + ")"
			}
			l = append(l, jobChange{s.seq, name, func() error { return undo(id) }})
		}
	}
	steps.Unlock()
	boxDone.Lock()
	for _, c := range boxDone.list {
		if c.Job == job {
			id := c.ID
			l = append(l, jobChange{c.seq, c.What, func() error { _, err := boxBack(id); return err }})
		}
	}
	boxDone.Unlock()
	slices.SortFunc(l, func(a, b jobChange) int { return int(int64(b.seq) - int64(a.seq)) })
	return l
}

// takeBackJob takes back all of a job and names what had to be left.
func takeBackJob(job string) (done int, left []string, err error) {
	l := jobChanges(job)
	if len(l) == 0 {
		return 0, nil, errors.New("That was taken back already")
	}
	for _, c := range l {
		if e := c.back(); e != nil {
			left = append(left, c.what+". "+e.Error())
		} else {
			done++
		}
	}
	return done, left, nil
}

// jobFiles are the file changes a job made, listed beside what else it did.
func jobFiles() (l []boxChange) {
	steps.Lock()
	defer steps.Unlock()
	for _, s := range steps.list {
		if s.job != "" {
			l = append(l, boxChange{ID: "f" + strconv.Itoa(s.id), What: s.words(), Job: s.job, seq: s.seq})
		}
	}
	return l
}
