package main

import "testing"

// A new step the box may run without a question must either keep a way back or say why there is nothing to take back.
func TestEveryStepOfTheBoxAsksOrHasAWayBack(t *testing.T) {
	seen := map[string]bool{}
	for _, a := range actions {
		if a.words == "" {
			continue
		}
		seen[a.id] = true
		way, why := waysBack[a.id] != nil, keepsNoUndo[a.id] != ""
		switch {
		case a.level == asks && a.plan != nil:
			if way || why {
				t.Errorf("%s asks, so it needs no line here", a.id)
			}
		case way == why:
			t.Errorf("%s needs a way back in waysBack, or a reason in keepsNoUndo, or to ask first", a.id)
		}
	}
	for id := range waysBack {
		if !seen[id] {
			t.Errorf("%s has a way back but the box does not offer it", id)
		}
	}
	for id := range keepsNoUndo {
		if !seen[id] {
			t.Errorf("%s has a reason but the box does not offer it", id)
		}
	}
}

func TestAStepIsTakenBackOnce(t *testing.T) {
	h, n := &hub{}, 0
	h.boxKeep("Test", func() error { n++; return nil })
	boxDone.Lock()
	id := boxDone.list[len(boxDone.list)-1].ID
	boxDone.Unlock()
	if _, err := boxBack(id); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if _, err := boxBack(id); err == nil || n != 1 {
		t.Error("taken back twice")
	}
}
