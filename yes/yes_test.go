package yes

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

var q = Question{Title: "Remove Example?", Lines: []string{"It frees 2 GB"}, Yes: "Remove it"}

func TestOneYesOneTime(t *testing.T) {
	var shown [][]Question
	n, d := 0, &Desk{Show: func(l []Question) {}}
	d.Show = func(l []Question) { shown = append(shown, l) }
	id, err := d.Ask(q, func() error { n++; return errors.New("busy") })
	if err != nil || n != 0 || len(shown) != 1 || shown[0][0].ID != id {
		t.Fatal(id, err, n, shown)
	}
	if err := d.Answer(id, true); err == nil || err.Error() != "busy" || n != 1 {
		t.Fatal("the work's own error must come back", err, n)
	}
	if d.Answer(id, true) != ErrGone || n != 1 || len(shown[len(shown)-1]) != 0 {
		t.Fatal("a second yes did something", n)
	}
	id, _ = d.Ask(q, func() error { n++; return nil })
	if d.Answer(id, false) != nil || d.Answer(id, true) != ErrGone || n != 1 || d.Answer("", true) != ErrGone {
		t.Fatal("a no was not a no", n)
	}
}

func TestTooLate(t *testing.T) {
	n, d := 0, &Desk{Life: 30 * time.Millisecond}
	id, _ := d.Ask(q, func() error { n++; return nil })
	time.Sleep(60 * time.Millisecond)
	if d.Answer(id, true) != ErrGone || n != 0 || len(d.Open()) != 0 {
		t.Fatal("an old question still worked")
	}
	if ok, err := d.Wait(context.Background(), q); ok || err != nil {
		t.Fatal("silence is not a yes", ok, err)
	}
}

func TestWait(t *testing.T) {
	d := &Desk{}
	for _, want := range []bool{true, false} {
		go func() {
			for len(d.Open()) == 0 {
				time.Sleep(time.Millisecond)
			}
			d.Answer(d.Open()[0].ID, want)
		}()
		if ok, err := d.Wait(context.Background(), q); ok != want || err != nil {
			t.Fatal(ok, err)
		}
	}
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer stop()
	if ok, err := d.Wait(ctx, q); ok || err == nil || len(d.Open()) != 0 {
		t.Fatal("a stopped job left its question", ok, err)
	}
}

func TestOnlyOneAnswerWins(t *testing.T) {
	var mu sync.Mutex
	n, d := 0, &Desk{}
	id, _ := d.Ask(q, func() error { mu.Lock(); n++; mu.Unlock(); return nil })
	var w sync.WaitGroup
	for range 40 {
		w.Add(1)
		go func() { defer w.Done(); d.Answer(id, true) }()
	}
	if w.Wait(); n != 1 {
		t.Fatal(n)
	}
}

func TestWhatIsShown(t *testing.T) {
	d := &Desk{}
	run := func() error { return nil }
	d.Ask(Question{Title: "Remove a\u202etxt.exe\nand more?", Lines: []string{"", " x\u200b "}, Yes: "Yes"}, run)
	if o := d.Open()[0]; o.Title != "Remove atxt.exe and more?" || len(o.Lines) != 1 || o.Lines[0] != "x" {
		t.Fatalf("%+v", o)
	}
	for _, bad := range []Question{{Title: "x"}, {Yes: "x"}, {Title: "x", Yes: "x", Lines: []string{strings.Repeat("a", 700)}}} {
		if _, err := d.Ask(bad, run); err != ErrBad {
			t.Fatal("shown although it is unclear", bad)
		}
	}
	if _, err := d.Ask(q, nil); err != ErrBad {
		t.Fatal("nothing to run")
	}
	for range 5 {
		d.Ask(q, run)
	}
	if _, err := d.Ask(q, run); err != ErrMany {
		t.Fatal("a flood of questions")
	}
}
