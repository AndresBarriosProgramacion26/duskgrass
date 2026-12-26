// Package phase says what the person is in the middle of, so that the rest of the program can wait when it should.
//
// It only decides. Looking for a game, a call or a focus time, and holding things back, is the caller's work.
package phase

import "time"

// Phase is one thing the person can be in the middle of. There is one at a time.
type Phase string

const (
	Working Phase = "working"
	Focus   Phase = "focus"
	Call    Phase = "call"
	Game    Phase = "game" // or anything else that has the whole screen
)

// rank says which wins when several are true, and which names a stretch that was more than one.
var rank = map[Phase]int{Working: 0, Focus: 1, Call: 2, Game: 3}

// Holds says whether notices and updates wait while this phase lasts.
func (p Phase) Holds() bool { return rank[p] > 0 }

// During names a stretch of this phase, as in "3 came during your call".
func (p Phase) During() string {
	switch p {
	case Game:
		return "full screen"
	case Call:
		return "your call"
	case Focus:
		return "focus time"
	}
	return ""
}

// Seen is what was found at one look.
type Seen struct {
	Game  bool // a game or another full screen is up
	Mic   bool // a program is using the microphone
	Focus bool // a timed session other than a game is running
}

const (
	// Settle is how long the microphone is in use before it counts as a call, so that a dictation or a test beep does not.
	Settle = 30 * time.Second
	// Linger is how long a phase goes on after it was last seen, so that stepping out of a game for a moment releases nothing.
	Linger = time.Minute
	// Told is how long what came during a stretch is pointed out after it.
	Told = 10 * time.Minute
)

// Tracker follows the phase from one look to the next. The zero value is ready.
type Tracker struct {
	now       Phase
	worst     Phase
	mic, gone time.Time
	from      time.Time // when the holding stretch that goes on began
	over      time.Time // when the last one ended
	overFrom  time.Time // and when it had begun
	overWorst Phase
}

// Look takes one reading and gives the phase from now on.
func (t *Tracker) Look(s Seen, at time.Time) Phase {
	if !s.Mic {
		t.mic = time.Time{}
	} else if t.mic.IsZero() {
		t.mic = at
	}
	p := Working
	switch {
	case s.Game:
		p = Game
	case s.Mic && at.Sub(t.mic) >= Settle:
		p = Call
	case s.Focus:
		p = Focus
	}
	was := t.Now()
	switch {
	case p.Holds():
		if !was.Holds() {
			t.from, t.worst = at, p
		}
		if rank[p] < rank[was] { // stepping down also waits, as leaving does
			if t.gone.IsZero() {
				t.gone = at
			}
			if at.Sub(t.gone) < Linger {
				return was
			}
		}
		t.gone, t.now = time.Time{}, p
		if rank[p] > rank[t.worst] {
			t.worst = p
		}
	case was.Holds():
		if t.gone.IsZero() {
			t.gone = at
		}
		if at.Sub(t.gone) >= Linger {
			t.overFrom, t.over, t.overWorst = t.from, at, t.worst
			t.gone, t.now = time.Time{}, p
		}
	default:
		t.now = p
	}
	return t.Now()
}

// Now is the phase as of the last look.
func (t *Tracker) Now() Phase {
	if t.now == "" {
		return Working
	}
	return t.now
}

// Ended gives the last holding stretch while it is still worth pointing out what came during it.
func (t *Tracker) Ended(at time.Time) (from time.Time, during string, ok bool) {
	if t.over.IsZero() || t.Now().Holds() || at.Sub(t.over) >= Told {
		return time.Time{}, "", false
	}
	return t.overFrom, t.overWorst.During(), true
}
