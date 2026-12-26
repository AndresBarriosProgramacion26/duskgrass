package lighter

import (
	"slices"
	"strings"
	"testing"
)

func pc(m map[string]int) func(Switch) (int, bool) {
	return func(s Switch) (int, bool) { v, ok := m[s.Name]; return v, ok }
}

func TestOffAndBack(t *testing.T) {
	m := map[string]int{"DiagTrack": Automatic, `\Microsoft\Windows\Feedback\Siuf\DmClient`: 0, `\Microsoft\Windows\Flighting\FeatureConfig\UsageDataReceiver`: 1}
	l := Find("reports").Off(pc(m))
	if len(l) != 2 || l[0].To != Disabled || l[1].To != 0 { // one is off already, the others are not on this PC
		t.Fatal(l)
	}
	made, ok, known := Made(l, Answer([]bool{true, true}, false))
	if !ok || !known || !slices.Equal(made, l) {
		t.Fatal(made, ok)
	}
	back := Back(made, func(s Switch) int { return m[s.Name] })
	if back[0].To != Automatic || back[1].To != 1 {
		t.Fatal(back)
	}
	if got, err := Unpack(Pack(back)); err != nil || !slices.Equal(got, back) {
		t.Fatal(got, err)
	}
}

func TestChangedSince(t *testing.T) {
	back := []Change{{Switch{Service, "WSearch"}, Late}, {Switch{Service, "DiagTrack"}, Automatic}, {Switch{Job, `\x`}, 1}}
	l := Still(back, pc(map[string]int{"WSearch": Manual, "DiagTrack": Disabled, `\x`: 1}))
	if len(l) != 2 || l[0].Name != "DiagTrack" || l[1].Name != `\x` {
		t.Fatal(l)
	}
}

func TestHalfDone(t *testing.T) {
	l := Find("edge").Off(func(Switch) (int, bool) { return Missing, true })
	made, ok, known := Made(l, Answer([]bool{true, false}, true))
	if ok || !known || len(made) != 1 || made[0] != l[0] {
		t.Fatal(made, ok)
	}
	if _, ok, known := Made(l, 0xC000013A); ok || known { // it was ended, which is no answer
		t.Fatal("an ended program counts as an answer")
	}
}

func TestOnlyTheList(t *testing.T) {
	for _, c := range []Change{
		{Switch{Service, "WinDefend"}, Disabled}, {Switch{Service, "WSearch"}, 0}, {Switch{Service, "WSearch"}, 9},
		{Switch{Rule, `Windows Defender|DisableAntiSpyware`}, 1}, {Switch{Rule, `Dsh|AllowNewsAndInterests`}, 7},
		{Switch{Job, `\Microsoft\Windows\UpdateOrchestrator\Schedule Scan`}, 0}, {Switch{Job, "WSearch"}, 0},
	} {
		if l, err := Unpack(Pack([]Change{c})); err == nil {
			t.Error("taken:", l)
		}
	}
	for _, s := range []string{"", "!", "W10", Pack(nil), Pack(make([]Change, 40))} {
		if _, err := Unpack(s); err == nil {
			t.Error("taken:", s)
		}
	}
}

func TestMatches(t *testing.T) {
	const p = `\Mozilla\Firefox Default Browser Agent *`
	if !Matches(p, `\Mozilla\Firefox Default Browser Agent 308046B0AF4A39CB`) || Matches(p, `\Mozilla\Firefox Background Update 1`) || Matches(p, `\Mozilla\Firefox Default Browser Agent \x`) || Matches(p, `\Mozilla\Firefox Default Browser Agent `) {
		t.Error("wrong")
	}
}

// What Windows needs for its safety and its updates is never on the list, whatever is added later.
func TestNeverSecurity(t *testing.T) {
	for _, p := range Parts {
		if p.ID == "" || p.Title == "" || p.Instead == "" || len(p.Lose) == 0 || len(p.Switches) == 0 || len(p.Switches) > 24 {
			t.Error("not complete:", p.ID)
		}
		for _, s := range p.Switches {
			n := strings.ToLower(s.Name)
			for _, w := range []string{"defend", "update", "wuau", "usosvc", "firewall", "mpssvc", "bfe", "cryptsvc", "wscsvc", "securityhealth", "samss", "vault", "systemrestore"} {
				if strings.Contains(n, w) {
					t.Errorf("%s has %s", p.ID, s.Name)
				}
			}
		}
	}
}
