//go:build windows

package main

import (
	"context"
	"errors"
	"net/http"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"field/flow"
	"field/year"
	"field/yes"

	"golang.org/x/sys/windows"
)

/* The year as a meadow: a blade for each day and a flower for each finished thing. Kept in data\year.json, on this PC only.
   The look at the PC that watchPast takes every 15 seconds also says whether somebody is here, so nothing of its own runs. */

const nobody = 5 * time.Minute // no key and no mouse for this long: nobody is at the PC

var myYear = sync.OnceValue(func() *year.Book {
	b := &year.Book{Path: data("year.json")}
	if apart != "" { // a test leaves the person's record alone
		b.Path = ""
	}
	return b
})

var yearSaved time.Time // only watchPast looks at it

func (h *hub) keepsYear() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return !h.set.NoYear
}

// tendYear is called with each look at the PC.
func (h *hub) tendYear(now time.Time, since time.Duration) {
	if !h.keepsYear() || since > time.Minute { // it slept
		return
	}
	if idle() < nobody || playing() {
		myYear().Here(now, since)
	}
	if now.Sub(yearSaved) > 10*time.Minute {
		yearSaved = now
		myYear().Save(now)
	}
}

// idle is how long ago the last key or movement of the mouse was, and nobody when Windows won't say.
func idle() time.Duration {
	if d, ok := lastTouched(); ok {
		return d
	}
	return nobody
}

// firstYear fills in the days before from Windows' own record of when the PC was on. It runs once, the first time.
func (h *hub) firstYear() {
	if !h.keepsYear() || !myYear().New() {
		return
	}
	for time.Sleep(time.Minute); playing(); time.Sleep(time.Minute) {
	}
	ctx, stop := context.WithTimeout(context.Background(), time.Minute)
	defer stop()
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return
	}
	c := exec.CommandContext(ctx, filepath.Join(dir, "wevtutil.exe"), "qe", "System", "/q:"+year.Query, "/f:xml")
	c.SysProcAttr = &windows.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW | windows.BELOW_NORMAL_PRIORITY_CLASS}
	if log, err := c.Output(); err == nil && h.keepsYear() {
		now := time.Now()
		myYear().Before(string(log), now)
		myYear().Save(now)
	}
}

// finished puts a flower into the year.
func (h *hub) finished(id, text string) error {
	if !h.keepsYear() {
		return nil
	}
	now := time.Now()
	if err := myYear().Finished(id, text, now); err != nil {
		return err
	}
	return myYear().Save(now)
}

// waitingTitle gives the words of something that waits, before it is marked as done.
func waitingTitle(id string, now time.Time) string {
	l, err := flows().Waiting(day(cloudDrive(drives())), time.Time{}, nil, now)
	if err != nil {
		return ""
	}
	for _, x := range [][]flow.Item{l.Now, l.Today, l.Soon, l.Time, l.Off} {
		for _, i := range x {
			if i.ID == id {
				return i.Title
			}
		}
	}
	return ""
}

func forgetYearPlan(*hub, string) (q yes.Question, run func() error, err error) {
	return yes.Question{Title: "Empty your year?", Yes: "Empty it", Grave: true, Lines: []string{"All its days and flowers go. It starts again from today"}}, andSetAside(myYear().Forget), nil
}

func (h *hub) yearRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /year", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		l, err := myYear().Lines(time.Now())
		give(w, map[string]any{"days": l, "on": h.keepsYear()}, err)
	})
}

var errYearOff = errors.New("Your year is switched off in Settings")

func (h *hub) finishedAction(text string) error {
	if !h.keepsYear() {
		return errYearOff
	}
	return h.finished("s"+strconv.FormatInt(time.Now().UnixNano(), 36), text)
}

func notFinished(id string) error {
	if !myYear().NotFinished(id) {
		return flow.ErrGone
	}
	return myYear().Save(time.Now())
}
