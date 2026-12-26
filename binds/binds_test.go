package binds

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type pretend struct {
	keys  map[int]chord
	taken map[chord]bool
	open  string
	held  []uint16
	sent  []Stroke
}

func (p *pretend) Take(id int, with, key uint16) bool {
	if p.taken[chord{with, key}] {
		return false
	}
	p.keys[id] = chord{with, key}
	return true
}
func (p *pretend) Free(id int)                            { delete(p.keys, id) }
func (p *pretend) Send(l []Stroke)                        { p.sent = l }
func (p *pretend) Held() []uint16                         { return p.held }
func (p *pretend) Running(guarded func(string) bool) bool { return p.open != "" && guarded(p.open) }

const own = `{"on":true,"protect":["Mine.exe"],"sets":[
 {"name":"One","apps":["One.exe"],"keys":[{"press":"Alt+D","send":"Ctrl+Tab","does":"Next"},{"press":"F13","send":"Ctrl+K Ctrl+S","does":"Two"}]},
 {"name":"Two","apps":["two.exe"],"keys":[{"press":"Alt+D","send":"Alt+Right","does":"Next"}]}]}`

func start(t *testing.T, text string) (*Binds, *pretend, string) {
	path := filepath.Join(t.TempDir(), "binds.json")
	if text != "" {
		os.WriteFile(path, []byte(text), 0o600)
	}
	p := &pretend{keys: map[int]chord{}, taken: map[chord]bool{}}
	return Open(path, p, func(n string) bool { return n == "listed.exe" }), p, path
}

func TestFollowsTheProgram(t *testing.T) {
	b, p, _ := start(t, own)
	for _, x := range []struct {
		exe  string
		full bool
		open string
		n    int
	}{{`C:\Apps\ONE.exe`, false, "", 2}, {"two.exe", false, "", 1}, {"other.exe", false, "", 0}, {"one.exe", false, "", 2}, {"one.exe", true, "", 0},
		{"one.exe", false, "rainbowsix.exe", 0}, {"one.exe", false, "", 2}, {"one.exe", false, "mine.exe", 0}, {"one.exe", false, "listed.exe", 0}, {"", false, "", 0}} {
		p.open = x.open
		if b.Front(x.exe, x.full); len(p.keys) != x.n {
			t.Errorf("%+v holds %d keys", x, len(p.keys))
		}
	}
	b.Front("one.exe", false)
	if b.Close(); len(p.keys) != 0 {
		t.Error("keys left after closing")
	}
}

func TestPress(t *testing.T) {
	b, p, _ := start(t, own)
	if b.Press(FirstID) {
		t.Error("a key that is not held was answered")
	}
	b.Front("one.exe", false)
	p.held = []uint16{0xA4}
	b.Press(FirstID)
	want := []Stroke{{vkNothing, false}, {vkNothing, true}, {0xA4, true}, {vkCtrl, false}, {9, false}, {9, true}, {vkCtrl, true}, {0xA4, false}, {vkNothing, false}, {vkNothing, true}}
	if len(p.sent) != len(want) {
		t.Fatal(p.sent)
	}
	for i := range want {
		if p.sent[i] != want[i] {
			t.Fatal(p.sent)
		}
	}
	p.held = nil
	b.Press(FirstID + 1)
	down := 0
	for _, s := range p.sent {
		if s.Up {
			down--
		} else {
			down++
		}
	}
	if down != 0 || len(p.sent) != 8 {
		t.Error("two chords", p.sent)
	}
}

func TestTakenElsewhere(t *testing.T) {
	b, p, _ := start(t, own)
	p.taken[chord{modAlt, 'D'}] = true
	b.Front("one.exe", false)
	for _, s := range b.View().Sets {
		if s.Name == "One" && (!s.Keys[0].Taken || s.Keys[1].Taken) {
			t.Error("the page would not say which key is taken")
		}
	}
}

func TestOnOff(t *testing.T) {
	b, p, path := start(t, "")
	b.Front("notepad.exe", false)
	if b.View().On || len(p.keys) != 0 {
		t.Fatal("it must be off until it is turned on")
	}
	os.WriteFile(path, []byte(strings.Replace(own, "true", "false", 1)), 0o600)
	b = Open(path, p, nil)
	if err := b.SetOn(true); err != nil {
		t.Fatal(err)
	}
	b.Front("one.exe", false)
	if len(p.keys) != 2 {
		t.Error("not on")
	}
	p.sent = nil
	b.SetOn(false)
	if !b.Press(FirstID) || p.sent != nil {
		t.Error("off must count before the keys are handed back")
	}
	if b.Front("one.exe", false); len(p.keys) != 0 || b.View().Last != "One" {
		t.Error("off must free the keys")
	}
	if v := Open(path, p, nil).View(); v.On || len(v.Sets) < 2 {
		t.Error("the person's own sets were lost")
	}
}

func TestDamaged(t *testing.T) {
	b, p, path := start(t, `{"on":true,`)
	b.Front("notepad.exe", false)
	if len(p.keys) != 0 || b.SetOn(true) == nil {
		t.Error("a damaged file must keep it off")
	}
	if x, _ := os.ReadFile(path); string(x) != `{"on":true,` {
		t.Error("the damaged file was overwritten")
	}
	for _, k := range []string{"A", "Shift+A", "Ctrl+Alt+E", "Alt+Nothing", "Alt"} {
		if b, _, _ := start(t, `{"on":true,"sets":[{"name":"X","apps":["x.exe"],"keys":[{"press":"`+k+`","send":"Ctrl+A"}]}]}`); b.bad == "" {
			t.Error(k, "was accepted")
		}
	}
}

func TestBuiltIn(t *testing.T) {
	b, p, _ := start(t, "")
	if b.bad != "" {
		t.Fatal(b.bad)
	}
	apps := map[string]bool{}
	for _, s := range b.sets {
		for _, a := range s.Apps {
			if apps[a] || a != strings.ToLower(a) || !strings.HasSuffix(a, ".exe") || b.guarded(a) {
				t.Error("program", a)
			}
			apps[a] = true
		}
		for _, k := range s.Keys {
			if k.Does == "" {
				t.Error(s.Name, k.Press, "says nothing")
			}
		}
	}
	_ = p
}
