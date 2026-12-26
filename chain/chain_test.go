package chain

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func play(t *testing.T, r *Runner, list []Step) Run {
	t.Helper()
	over := make(chan Run, 1)
	r.Changed = func(x Run) {
		if x.Over {
			over <- x
		}
	}
	if _, err := r.Start(list); err != nil {
		t.Fatal(err)
	}
	select {
	case x := <-over:
		return x
	case <-time.After(5 * time.Second):
		t.Fatal("never over")
	}
	return Run{}
}

func states(r Run) (s string) {
	for _, x := range r.List {
		s += x.State + " "
	}
	return strings.TrimSpace(s)
}

func TestRunner(t *testing.T) {
	did := ""
	r := &Runner{Do: func(_ context.Context, s Step) (string, error) {
		did += s.Name
		switch s.Action {
		case "bad":
			return "", errors.New("no such thing")
		case "no":
			return "", ErrNo
		}
		return "Did " + s.Name, nil
	}}
	if x := play(t, r, []Step{{Name: "a"}, {Name: "b"}}); x.List[1].Words != "Did b" || states(x) != "done done" || did != "ab" {
		t.Fatal(x, did)
	}
	did = ""
	if x := play(t, r, []Step{{Action: "bad", Name: "a"}, {Name: "b"}, {Name: "c", Careful: true}}); states(x) != "failed done left" || did != "ab" || x.List[0].Why != "no such thing" {
		t.Fatal(x, did)
	}
	if x := play(t, r, []Step{{Action: "no", Name: "a", Careful: true}, {Name: "b", Careful: true}, {Name: "c"}}); states(x) != "left left done" {
		t.Fatal(x)
	}
	if _, err := r.Start(nil); err == nil {
		t.Fatal("nothing was started")
	}
	if _, err := r.Start(make([]Step, 6)); err == nil {
		t.Fatal("six were started")
	}
}

func TestStop(t *testing.T) {
	in := make(chan bool, 1)
	r := &Runner{Do: func(ctx context.Context, s Step) (string, error) { in <- true; <-ctx.Done(); return "", ctx.Err() }}
	go func() {
		<-in
		if _, err := r.Start([]Step{{Name: "x"}}); err != ErrBusy {
			t.Error(err)
		}
		r.Stop()
	}()
	if x := play(t, r, []Step{{Name: "a"}, {Name: "b"}}); states(x) != "left left" {
		t.Fatal(x)
	}
	r.Do = func(context.Context, Step) (string, error) { return "", nil }
	if x := play(t, r, []Step{{Name: "a"}}); states(x) != "done" {
		t.Fatal("not free again", x)
	}
	r.Stop()
}

func TestTidy(t *testing.T) {
	l := Tidy([]Step{{Page: "pc"}, {Action: "app", Name: "Zen "}, {Action: "app", Name: "zen"}, {Page: "games"}, {Action: "mute"}})
	if len(l) != 3 || l[0].Name != "Zen" || l[1].Action != "mute" || l[2].Page != "games" {
		t.Fatal(l)
	}
}

func TestTalk(t *testing.T) {
	k, now := &Talk{}, time.Now()
	for _, q := range []string{"1", "2", "3", "4", "5"} {
		k.Add(q, "x", now)
	}
	k.Add(strings.Repeat("a", 700), "x", now)
	if b := k.Before(now.Add(9 * time.Minute)); len(b) != 4 || b[0].Asked != "2" {
		t.Fatal(b)
	}
	if b := k.Before(now.Add(11 * time.Minute)); len(b) != 0 {
		t.Fatal(b)
	}
	k.Add("1", "x", now)
	k.Forget()
	if len(k.Before(now)) != 0 {
		t.Fatal("kept")
	}
}

func TestStopSaysWhetherAnAIChoseTheList(t *testing.T) {
	for _, ai := range []bool{true, false} {
		going, over := make(chan bool), make(chan Run, 8)
		r := &Runner{
			Do: func(ctx context.Context, _ Step) (string, error) { going <- true; <-ctx.Done(); return "", ctx.Err() },
			Changed: func(x Run) {
				if x.Over {
					over <- x
				}
			},
		}
		if r.Stop() {
			t.Fatal("nothing was running")
		}
		if _, err := r.Start([]Step{{Action: "a", AI: ai}}); err != nil {
			t.Fatal(err)
		}
		<-going
		if first, second := r.Stop(), r.Stop(); first != ai || second {
			t.Fatal(ai, first, second)
		}
		<-over
	}
}

// A saved job stops at the first step that does not work.
func TestWholeStopsAtAFailure(t *testing.T) {
	var did []string
	over := make(chan Run, 1)
	r := Runner{Do: func(_ context.Context, s Step) (string, error) {
		did = append(did, s.Action)
		if s.Action == "mode" {
			return "", errors.New("gone")
		}
		return "", nil
	}, Changed: func(x Run) {
		if x.Over {
			over <- x
		}
	}}
	if _, err := r.Start([]Step{{Action: "mode", Whole: true}, {Action: "app", Whole: true}}); err != nil {
		t.Fatal(err)
	}
	if x := <-over; x.List[1].State != "left" || len(did) != 1 {
		t.Error(x.List, did)
	}
}
