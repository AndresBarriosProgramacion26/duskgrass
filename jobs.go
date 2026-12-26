//go:build windows

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"

	"field/eta"
	"field/vitals"
)

/* Work that takes a while, such as unpacking an archive. The page shows it on every view and can stop it. */

type job struct {
	ID    string   `json:"id"`
	Title string   `json:"title"`
	Done  int64    `json:"done"`
	Total int64    `json:"total"` // 0 when it can't be known
	State string   `json:"state"` // runs, done or failed
	Note  string   `json:"note,omitempty"`
	Dir   string   `json:"dir,omitempty"`  // the folder it changed
	Made  []string `json:"made,omitempty"` // the names of what it made there
	Undo  int      `json:"undo,omitempty"` // the step that takes it back
	stop  context.CancelFunc
	Stays bool `json:"stays,omitempty"` // an installer at work, which is not stopped
	// for work from the queue: what it is there
	kind, key string

	// how much longer, see package eta; the times are Unix milliseconds, and the page counts down to them
	Ends  int64  `json:"ends,omitempty"`  // when it should be done
	Early int64  `json:"early,omitempty"` // with Latest, when earlier runs differed too much for one time
	Last  int64  `json:"latest,omitempty"`
	Takes int    `json:"takes,omitempty"` // for one that waits: how many seconds it usually takes
	Late  bool   `json:"late,omitempty"`  // longer than before, or it stopped moving
	pace  string // the kind of work, for its record; empty keeps none
	trip  *eta.Trip
}

// guess fills in how much longer a running job has. It says whether what is on show changed.
func (j *job) guess(now time.Time) bool {
	was := [3]int64{j.Ends, j.Early, j.Last}
	late := j.Late
	j.Ends, j.Early, j.Last, j.Late = 0, 0, 0, false
	if j.State == "runs" && j.trip != nil {
		l := j.trip.Left(now)
		j.Late = l.Late
		if l.Known {
			// to the second, so that an estimate that holds still is not told again
			at := func(d time.Duration) int64 { return now.Add(d).Round(time.Second).UnixMilli() }
			j.Ends = at(l.Mid)
			if l.High > l.Low {
				j.Early, j.Last = at(l.Low), at(l.High)
			}
		}
	}
	near := func(a, b int64) bool { return a-b <= 1000 && b-a <= 1000 }
	return late != j.Late || !near(was[0], j.Ends) || !near(was[1], j.Early) || !near(was[2], j.Last)
}

// done writes down how long work took that ended well.
func (j *job) done(now time.Time) {
	if j.pace != "" && j.trip != nil {
		vitals.Ran(j.pace, j.trip.Ran(now))
	}
	j.trip = nil
}

// outcome is what some work left behind.
type outcome struct {
	note string   // the words for its end
	made []string // full paths, all in one folder
	undo int      // from keepStep
}

// onlyWords is for work that leaves nothing the page could show or take back.
func onlyWords(work func(context.Context, func(done, total int64)) (string, error)) func(context.Context, func(done, total int64)) (outcome, error) {
	return func(ctx context.Context, progress func(done, total int64)) (outcome, error) {
		note, err := work(ctx, progress)
		return outcome{note: note}, err
	}
}

type jobList struct {
	sync.Mutex
	n      int
	list   []*job
	send   func(string, any)
	sentAt time.Time
	clock  bool // the loop that looks at estimates between reports of progress is going
}

// watch keeps estimates current while anything runs: a job that reports no progress, or stopped reporting it, still has
// to count down and to say when it is late. Locked.
func (l *jobList) watch() {
	if l.clock {
		return
	}
	l.clock = true
	go func() {
		for range time.Tick(2 * time.Second) {
			l.Lock()
			running, changed := false, false
			for _, j := range l.list {
				if j.State == "runs" && j.trip != nil {
					running = true
					changed = j.guess(time.Now()) || changed
				}
			}
			if changed {
				l.tell(true)
			}
			if !running {
				l.clock = false
				l.Unlock()
				return
			}
			l.Unlock()
		}
	}()
}

var jobs jobList

func (l *jobList) tell(now bool) { // locked
	if !now && time.Since(l.sentAt) < 300*time.Millisecond || l.send == nil {
		return
	}
	l.sentAt = time.Now()
	out := []job{}
	for _, j := range l.list {
		out = append(out, *j)
	}
	l.send("jobs", out)
}

// start runs work in the background. What it made counts even when it was stopped. dir is the folder the page should read again.
func (l *jobList) start(title, dir string, work func(ctx context.Context, progress func(done, total int64)) (outcome, error)) {
	l.startAs("", 0, title, dir, work)
}

// startAs is start for a kind of work whose times are remembered, so that the next one can say how long it has from the
// first moment. size is the bytes to work through, or 0 when the progress itself counts bytes or nothing is known.
func (l *jobList) startAs(pace string, size int64, title, dir string, work func(ctx context.Context, progress func(done, total int64)) (outcome, error)) {
	ctx, stop := context.WithCancel(context.Background())
	var past []eta.Run
	if pace != "" {
		past = vitals.Runs(healthPath(), pace)
	}
	l.Lock()
	l.n++
	j := &job{ID: strconv.Itoa(l.n), Title: title, State: "runs", Dir: dir, stop: stop, pace: pace, trip: eta.New(past, size, time.Now())}
	j.guess(time.Now())
	l.watch()
	l.list = append(l.list, j)
	l.tell(true)
	l.Unlock()
	go func() {
		defer stop()
		out, err := work(ctx, func(done, total int64) {
			l.Lock()
			j.Done, j.Total = done, total
			if j.trip != nil {
				j.trip.Seen(done, total, time.Now())
				j.guess(time.Now())
			}
			l.tell(false)
			l.Unlock()
		})
		l.Lock()
		switch j.State, j.Note = "done", out.note; {
		case ctx.Err() != nil:
			j.State, j.Note = "failed", "Stopped"
		case err != nil:
			j.State, j.Note = "failed", err.Error()
		}
		if j.State == "done" {
			j.done(time.Now())
		}
		j.guess(time.Now())
		if len(out.made) > 0 {
			j.Dir, j.Undo = filepath.Dir(out.made[0]), out.undo
			for _, p := range out.made[:min(len(out.made), 50)] {
				j.Made = append(j.Made, filepath.Base(p))
			}
		}
		l.tell(true)
		l.Unlock()
		time.Sleep(5 * time.Second)
		l.Lock()
		l.list = slices.DeleteFunc(l.list, func(x *job) bool { return x == j })
		l.tell(true)
		l.Unlock()
	}()
}

func (l *jobList) routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /job", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Stop string `json:"stop"`
			Now  string `json:"now"` // start it on this connection all the same
			Use  string `json:"use"` // from now on, large things may come over this connection
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&b) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		if b.Use != "" {
			if n := networkNow(); n.Name != "" {
				later.Pick(append(later.Picked(), n.Name))
			}
		}
		var kind, key string
		l.Lock()
		for _, j := range l.list {
			if j.ID == b.Stop && !j.Stays {
				j.stop()
			}
			if j.ID == b.Now {
				kind, key = j.kind, j.key
			}
		}
		l.Unlock()
		if kind != "" { // the queue tells the strip, which needs the list unlocked
			later.Now(kind, key)
		}
	})
}
