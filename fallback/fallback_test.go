package fallback

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

type build struct {
	t         *testing.T
	exe, log  string
	at        time.Time
	sayingWhy bool
}

func start(t *testing.T) *build {
	dir := t.TempDir()
	b := &build{t: t, exe: filepath.Join(dir, "Duskgrass.exe"), log: filepath.Join(dir, "data", "breaks.txt"), at: time.Now()}
	b.put("one")
	return b
}

func (b *build) put(s string) {
	if err := os.WriteFile(b.exe, []byte(s), 0o700); err != nil {
		b.t.Fatal(err)
	}
}

// breaks breaks the program once, after has passed.
func (b *build) breaks(exe string, after time.Duration, want Choice) {
	b.t.Helper()
	b.at = b.at.Add(after)
	if got := Next(exe, true, b.sayingWhy, b.log, b.at); got != want {
		b.t.Errorf("got %d, want %d", got, want)
	}
}

func read(p string) string { s, _ := os.ReadFile(p); return string(s) }

func TestEndedByWish(t *testing.T) {
	b := start(t)
	if Next(b.exe, false, false, b.log, b.at) != Stay {
		t.Error("a build that was closed stays closed")
	}
}

func TestNothingToGoBackTo(t *testing.T) { // the first switch, with no good copy yet
	b := start(t)
	for range 3 {
		b.breaks(b.exe, time.Second, Again)
	}
	b.breaks(b.exe, time.Second, Stay)
	b.breaks(b.exe, 11*time.Minute, Again) // a fault much later is a new one
}

func TestGoesBack(t *testing.T) {
	b := start(t)
	if err := Keep(b.exe); err != nil {
		t.Fatal(err)
	}
	good := Path(b.exe)
	if read(good) != "one" {
		t.Fatal("the good copy is not beside the program")
	}
	b.put("two, which fails")
	for range 3 {
		b.breaks(b.exe, time.Second, Again)
	}
	b.breaks(b.exe, time.Second, GoBack)
	b.breaks(b.exe, time.Hour, GoBack) // the next sign-in does not try it over again

	for range 3 {
		b.breaks(good, time.Second, Again) // the good one has its own tries
	}
	b.breaks(good, time.Second, Stay)

	b.put("three, newly put in")
	b.breaks(b.exe, time.Second, Again)
}

func TestDiesNowAndThen(t *testing.T) {
	b := start(t)
	Keep(b.exe)
	b.put("two")
	for range 3 {
		b.breaks(b.exe, 4*time.Hour, Again)
	}
	b.breaks(b.exe, 4*time.Hour, GoBack)
}

func TestSaidWhy(t *testing.T) {
	b := start(t)
	b.sayingWhy = true
	b.breaks(b.exe, time.Second, Stay)
	Keep(b.exe)
	b.put("two")
	b.breaks(b.exe, time.Second, GoBack)
}

func TestKeepAndNames(t *testing.T) {
	b := start(t)
	good := Path(b.exe)
	if Broke(b.exe, b.log, b.at) {
		t.Error("nothing broke yet")
	}
	b.breaks(b.exe, time.Second, Again)
	if !Broke(b.exe, b.log, b.at) || Broke(b.exe, b.log, b.at.Add(25*time.Hour)) {
		t.Error("a break counts for a day")
	}
	if Real(good) != b.exe || Real(b.exe) != b.exe {
		t.Error("the good copy goes by the program's own name")
	}
	Keep(b.exe)
	if err := Keep(good); err != nil || read(good) != "one" {
		t.Fatal("the good copy must not change when it runs itself", err)
	}
	b.put("two")
	if err := Keep(b.exe); err != nil || read(good) != "two" {
		t.Fatal("a build that runs well takes the place", err)
	}
}

func TestOther(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "Duskgrass.exe")
	write := func(p, s string) {
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(exe, "new")
	if Other(exe) {
		t.Fatal("no good copy yet")
	}
	write(Path(exe), "new")
	if Other(exe) {
		t.Fatal("the good copy is the same build")
	}
	write(Path(exe), "old")
	if !Other(exe) || Other(Path(exe)) {
		t.Fatal("only the build in use has another to go to")
	}
}

func TestGuardFrom(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "Duskgrass.exe")
	write := func(p, s string) {
		if err := os.WriteFile(p, []byte(s), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write(exe, "one")
	write(Path(exe), "older, kept without a note")
	if g := GuardFrom(exe); g != exe {
		t.Fatal("a copy that says nothing of guarding was asked:", g)
	}
	if err := Keep(exe); err != nil {
		t.Fatal(err)
	}
	if g := GuardFrom(exe); g != exe {
		t.Fatal("the same build needs no other guard:", g)
	}
	write(exe, "two, new")
	g := GuardFrom(exe)
	if g != filepath.Join(dir, "Duskgrass-guard.exe") {
		t.Fatal("the good build was not asked:", g)
	}
	if b, _ := os.ReadFile(g); string(b) != "one" {
		t.Fatal("the guard is not the good build:", string(b))
	}
	write(Path(exe), "replaced by someone who left no note")
	if g := GuardFrom(exe); g != exe {
		t.Fatal("a stale note was trusted:", g)
	}
}
