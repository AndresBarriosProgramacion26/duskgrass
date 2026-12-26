// Package yes holds the questions Duskgrass asks before it does something that can't simply be taken back.
//
// A question says in plain words exactly what will happen. The yes counts once, only for that question and only
// for a while. What the page or an AI sends is never more than the question's number: the work itself stays here.
package yes

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"
)

// Question is what the person reads.
type Question struct {
	ID    string   `json:"id"`
	Title string   `json:"title"`           // what is about to happen, as a question: "Remove Example Player?"
	Lines []string `json:"lines"`           // what that means, one fact each
	Yes   string   `json:"yes"`             // the words on the button: "Remove it"
	From  string   `json:"from,omitempty"`  // who asks, when it was not the person's own click: "Claude"
	Grave bool     `json:"grave,omitempty"` // it can't be undone
	Done  string   `json:"done,omitempty"`  // said after a yes that worked, when nothing else would show it
	AI    bool     `json:"-"`               // chosen by the AI in the ask box, from the person's own words, so From stays empty
	// Refused is called after a no to this question.
	Refused func() `json:"-"`
}

var (
	ErrGone = errors.New("That question is no longer open. Nothing was done")
	ErrMany = errors.New("Other questions are waiting for your answer first")
	ErrBad  = errors.New("That question could not be shown. Nothing was done")
)

const (
	most    = 6
	longest = 600 // letters in one line
)

type waiting struct {
	Question
	run   func() error // nil when a caller waits for the answer itself
	heard chan bool
	until time.Time
}

// Desk keeps the open questions. Show is called with all of them whenever they change, never while the desk is locked.
type Desk struct {
	Show func([]Question)
	Life time.Duration // how long a question stays open; 10 minutes when zero
	// Heard is told each answer to a question somebody other than the person asked, or that the ask box's AI chose.
	Heard func(q Question, ok bool)

	mu     sync.Mutex
	open   []*waiting
	showMu sync.Mutex
}

// Ask shows q and returns at once. run happens only after a yes, and its error goes to whoever gave the answer.
func (d *Desk) Ask(q Question, run func() error) (string, error) {
	if run == nil {
		return "", ErrBad
	}
	w, err := d.add(q, run)
	if err != nil {
		return "", err
	}
	return w.ID, nil
}

// Wait shows q and returns true only after a yes to exactly that. No answer in time, a no or an ended ctx is false.
func (d *Desk) Wait(ctx context.Context, q Question) (bool, error) {
	w, err := d.add(q, nil)
	if err != nil {
		return false, err
	}
	select {
	case ok := <-w.heard:
		return ok, nil
	case <-ctx.Done():
	case <-time.After(time.Until(w.until)):
	}
	if d.take(w.ID) == nil { // answered in the same moment: that answer counts
		return <-w.heard, nil
	}
	return false, ctx.Err()
}

// Answer ends a question. With a yes it does the work and returns how that went.
func (d *Desk) Answer(id string, ok bool) error {
	w := d.take(id)
	if w == nil {
		return ErrGone
	}
	if (w.From != "" || w.AI) && d.Heard != nil {
		d.Heard(w.Question, ok)
	}
	if w.run == nil {
		w.heard <- ok
		return nil
	}
	if !ok {
		if w.Refused != nil {
			w.Refused()
		}
		return nil
	}
	return w.run()
}

// Open lists the questions that still wait, oldest first.
func (d *Desk) Open() []Question {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.list()
}

func (d *Desk) list() []Question {
	now := time.Now()
	l := []Question{}
	for _, w := range d.open {
		if now.Before(w.until) {
			l = append(l, w.Question)
		}
	}
	return l
}

func (d *Desk) add(q Question, run func() error) (*waiting, error) {
	q.Title, q.Yes = clean(q.Title), clean(q.Yes)
	lines := []string{}
	for _, l := range q.Lines {
		if l = clean(l); l != "" {
			lines = append(lines, l)
		}
	}
	q.Lines, q.From = lines, clean(q.From)
	if q.Title == "" || q.Yes == "" { // a yes to nothing in particular is no yes
		return nil, ErrBad
	}
	for _, l := range append([]string{q.Title}, q.Lines...) {
		if len(l) > longest { // cutting it would hide a part of what is agreed to
			return nil, ErrBad
		}
	}
	b := make([]byte, 12)
	rand.Read(b)
	q.ID = hex.EncodeToString(b)
	life := d.Life
	if life == 0 {
		life = 10 * time.Minute
	}
	w := &waiting{q, run, make(chan bool, 1), time.Now().Add(life)}
	d.mu.Lock()
	if len(d.list()) >= most {
		d.mu.Unlock()
		return nil, ErrMany
	}
	d.open = append(d.open, w)
	d.mu.Unlock()
	time.AfterFunc(life, func() { d.take(w.ID) })
	d.show()
	return w, nil
}

// take removes a question and gives it to one caller only.
func (d *Desk) take(id string) *waiting {
	d.mu.Lock()
	i := slices.IndexFunc(d.open, func(w *waiting) bool { return w.ID == id })
	if i < 0 {
		d.mu.Unlock()
		return nil
	}
	w := d.open[i]
	d.open = slices.Delete(d.open, i, i+1)
	d.mu.Unlock()
	d.show()
	if !time.Now().Before(w.until) {
		if w.run == nil {
			w.heard <- false
		}
		return nil
	}
	return w
}

func (d *Desk) show() {
	if d.Show == nil {
		return
	}
	d.showMu.Lock() // in order, so that the page never ends on an older list
	defer d.showMu.Unlock()
	d.Show(d.Open())
}

// Clean is a line as a question shows it.
func Clean(s string) string { return clean(s) }

// clean keeps a name from drawing a second line, hiding text or turning it around. The joiners stay: Sinhala needs them.
func clean(s string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		switch {
		case r < 32 || r == 127 || r == 0x2028 || r == 0x2029:
			return ' '
		case r == 0x200b || r == 0x200e || r == 0x200f || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 || r == 0xfeff || r >= 0xe0000 && r <= 0xe007f: // the last are tags, which carry unseen letters
			return -1
		}
		return r
	}, s)), " ")
}
