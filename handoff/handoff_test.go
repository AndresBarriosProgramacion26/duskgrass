package handoff

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

/* A made-up Claude: this test program itself, told by its environment what to do. */
func TestMain(m *testing.M) {
	how := os.Getenv("MADE_UP")
	if how == "" && os.Getenv("OPENCODE_CONFIG_CONTENT") != "" && len(os.Args) > 1 && os.Args[1] == "run" {
		how = "opencode"
	}
	if how == "" {
		os.Exit(m.Run())
	}
	say := func(s string) { os.Stdout.WriteString(s + "\n") }
	in := make([]byte, 4096)
	n, _ := os.Stdin.Read(in)
	os.WriteFile("../seen.txt", []byte(strings.Join(os.Args[1:], " ")+"\n"+string(in[:n])+"\n"+strings.Join(os.Environ(), "\n")), 0o600)
	if how == "opencode" {
		say(`{"type":"tool_use","sessionID":"o-1","part":{"tool":"write","state":{"input":{"filePath":"list.md"}}}}`)
		os.WriteFile("list.md", []byte("x"), 0o600)
		say(`{"type":"text","sessionID":"o-1","part":{"text":"Tidied."}}`)
		os.Exit(0)
	}
	say(`{"type":"system","subtype":"init","session_id":"s-1"}`)
	switch how {
	case "works":
		say(`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"WebFetch","input":{"url":"https://www.example.com/a?b=secret"}}]}}`)
		os.WriteFile("Plan.md", []byte("x"), 0o600)
		say(`not json at all`)
		say(`{"type":"result","subtype":"success","is_error":false,"result":" The answer. ","session_id":"s-1"}`)
	case "signedout":
		say(`{"type":"assistant","error":"authentication_failed","message":{"content":[{"type":"text","text":"x"}]}}`)
		say(`{"type":"result","subtype":"success","is_error":true,"result":"Please run /login"}`)
		os.Exit(1)
	case "limit":
		say(`{"type":"result","is_error":true,"result":"You've reached your limit"}`)
		os.Exit(1)
	case "breaks":
		os.Stderr.WriteString("it broke\nmore")
		os.Exit(3)
	case "hangs":
		time.Sleep(time.Minute)
	}
	os.Exit(0)
}

func desk(t *testing.T, how string) *Desk {
	t.Setenv("ANTHROPIC_API_KEY", "a-paid-key")
	return &Desk{Dir: filepath.Join(t.TempDir(), "jobs"), Program: func() string { return os.Args[0] }, Env: func(e []string) []string { return append(e, "MADE_UP="+how) }}
}

func wait(t *testing.T, d *Desk, id string) Job {
	t.Helper()
	for range 400 {
		for _, j := range d.List() {
			if j.ID == id && j.State != "going" {
				return j
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("it never ended")
	return Job{}
}

func TestWorks(t *testing.T) {
	d := desk(t, "works")
	id, err := d.Start("Find a printer\nunder 30,000", nil, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	j := wait(t, d, id)
	if j.State != "asks" || j.Turns[0].Answer != "The answer." || !slices.Equal(j.Made, []string{"Plan.md"}) || j.Session != "s-1" || j.Seen || j.Name() != "Find a printer" {
		t.Errorf("%+v", j)
	}
	b, _ := os.ReadFile(filepath.Join(d.Dir, id, "seen.txt"))
	seen := string(b)
	if strings.Contains(seen, "a-paid-key") || !strings.Contains(seen, "--restricted") || strings.Contains(seen, "WebFetch") || strings.Contains(seen, "Write,") || strings.Contains(seen, "Bash") || !strings.Contains(seen, "Do not do it yet") || !strings.Contains(seen, "under 30,000") {
		t.Error(seen)
	}
	if strings.Contains(strings.SplitN(seen, "Find a printer", 2)[0], "printer") {
		t.Error("the words are in the command line")
	}
	if err := d.More(id, "Make it shorter"); err != nil {
		t.Fatal(err)
	}
	if j = wait(t, d, id); j.State != "done" || len(j.Turns) != 2 || j.Turns[1].Answer != "The answer." {
		t.Errorf("%+v", j)
	}
	// the answer to the reading is what starts the work, with what work needs
	if b, _ = os.ReadFile(filepath.Join(d.Dir, id, "seen.txt")); !strings.Contains(string(b), "--resume s-1") || !strings.Contains(string(b), "WebFetch") || !strings.Contains(string(b), "For you to check") || strings.Contains(string(b), "Do not do it yet") {
		t.Error("the work turn:", string(b))
	}
	if d.More(id, "") == nil {
		t.Error("nothing was asked, but it went on")
	}
	// after Duskgrass starts again
	d = &Desk{Dir: d.Dir}
	if l := d.List(); len(l) != 1 || l[0].Turns[1].Ask != "Make it shorter" {
		t.Errorf("%+v", l)
	}
	if p, err := d.Path(id, "Plan.md"); err != nil || filepath.Base(p) != "Plan.md" {
		t.Error(err)
	}
	for _, n := range []string{"../job.json", "../seen.txt", "job.json", ""} {
		if _, err := d.Path(id, n); err == nil {
			t.Error("gave the path of", n)
		}
	}
	if d.Remove(id) != nil || len(d.List()) != 0 {
		t.Error("remove")
	}
}

func TestFiles(t *testing.T) {
	d := desk(t, "works")
	out := t.TempDir()
	put := func(name, text string) string {
		p := filepath.Join(out, name)
		os.MkdirAll(filepath.Dir(p), 0o700)
		os.WriteFile(p, []byte(text), 0o600)
		return p
	}
	a, private := put("prices.csv", "1"), put("Notes/shop.md", "2")
	d.Refuse = func(p string) error {
		if strings.Contains(p, "Notes") {
			return errors.New("private")
		}
		return nil
	}
	link := filepath.Join(out, "harmless.md")
	if os.Symlink(private, link) == nil {
		if _, err := d.Files([]string{link}); err == nil {
			t.Error("a link led to a private file")
		}
	}
	for _, l := range [][]string{{private}, {a, private}, {out}, {filepath.Join(out, "none")}, {"prices.csv"}, {a, put("x/Prices.csv", "3")}} {
		if _, err := d.Files(l); err == nil {
			t.Error("accepted", l)
		}
	}
	f, err := d.Files([]string{a})
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(a, []byte("changed after it was shown"), 0o600)
	if _, err := d.Start("Read it", f, time.Now()); err == nil || len(d.List()) != 0 {
		t.Error("another file went than the one that was shown")
	}
	f, _ = d.Files([]string{a})
	id, err := d.Start("Read it", f, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if j := wait(t, d, id); !slices.Equal(j.Given, []string{"prices.csv"}) || !slices.Equal(j.Made, []string{"Plan.md"}) {
		t.Errorf("%+v", j)
	}
	if b, _ := os.ReadFile(filepath.Join(d.Dir, id, "seen.txt")); strings.Contains(string(b), "WebFetch") || strings.Contains(string(b), "WebSearch") {
		t.Error("a job with files can use the web")
	}
}

func TestEnds(t *testing.T) {
	for how, want := range map[string]string{"signedout": "Claude is not signed in on this PC yet", "limit": "You've reached your limit", "breaks": "Claude ended without an answer: it broke"} {
		d := desk(t, how)
		id, err := d.Start("x", nil, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if j := wait(t, d, id); j.State != "failed" || j.Why != want || j.SignIn != (how == "signedout") {
			t.Errorf("%s: %+v", how, j)
		}
	}
	d := desk(t, "hangs")
	one, _ := d.Start("x", nil, time.Now())
	two, _ := d.Start("y", nil, time.Now())
	if _, err := d.Start("z", nil, time.Now()); err != errBusy {
		t.Error("three at once")
	}
	if d.Remove(one) == nil || d.More(one, "x") == nil {
		t.Error("changed while it works")
	}
	began := time.Now()
	d.Stop(one)
	if j := wait(t, d, one); j.State != "stopped" || time.Since(began) > 7*time.Second {
		t.Errorf("%+v", j)
	}
	other := &Desk{Dir: d.Dir}
	if l := other.List(); l[slices.IndexFunc(l, func(j Job) bool { return j.ID == two })].Why != "Duskgrass was closed before it finished" {
		t.Error("a job that was cut off still goes")
	}
	d.StopAll()
	wait(t, d, two)
	d.Program = func() string { return "" }
	if _, err := d.Start("x", nil, time.Now()); err != ErrNone {
		t.Error(err)
	}
	d.Program = func() string { return filepath.Join(d.Dir, "none.exe") }
	if _, err := d.Start("x", nil, time.Now()); err == nil {
		t.Error("a missing program started")
	}
}

// With the real program and a made-up service: CLAUDE_REAL=claude SERVICE=http://127.0.0.1:8099 go test ./handoff -run Real
func TestReal(t *testing.T) {
	exe, at := os.Getenv("CLAUDE_REAL"), os.Getenv("SERVICE")
	if exe == "" || at == "" {
		t.Skip("no real program")
	}
	path, err := exec.LookPath(exe)
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	d := &Desk{Dir: filepath.Join(home, "jobs"), Program: func() string { return path }, Env: func([]string) []string {
		return []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "NO_PROXY=127.0.0.1", "ANTHROPIC_BASE_URL=" + at, "ANTHROPIC_API_KEY=not-a-key"}
	}}
	id, err := d.Start("Do it", nil, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for range 60 {
		if d.List()[0].State != "going" {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	j := wait(t, d, id)
	if j.State != "asks" {
		t.Errorf("%+v", j)
	}
	if err := d.More(id, "And again"); err != nil {
		t.Fatal(err)
	}
	for range 60 {
		if d.List()[0].State != "going" {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if j = wait(t, d, id); j.State != "done" || len(j.Turns) != 2 || !slices.Equal(j.Made, []string{"note.md"}) {
		t.Errorf("%+v", j)
	}
}

func TestKeep(t *testing.T) {
	d, to := desk(t, "works"), t.TempDir()
	os.MkdirAll(filepath.Join(d.work("a"), "in"), 0o700)
	os.WriteFile(filepath.Join(d.work("a"), "plan.md"), []byte("one"), 0o600)
	os.WriteFile(filepath.Join(d.work("a"), "in", "list.csv"), []byte("two"), 0o600)
	os.WriteFile(filepath.Join(to, "plan.md"), []byte("mine"), 0o600)
	d.List()
	d.list = []*Job{{ID: "a", Turns: []Turn{{Ask: "What is 3/4 of: this?"}}, Made: []string{"plan.md"}, State: "done"}}
	if n, err := d.Keep("a", to); err != nil || n != "plan (2).md" {
		t.Fatal(n, err)
	}
	if b, _ := os.ReadFile(filepath.Join(to, "plan.md")); string(b) != "mine" {
		t.Fatal("written over")
	}
	d.list[0].Made = append(d.list[0].Made, "in/list.csv")
	n, err := d.Keep("a", to)
	if err != nil || n != "Claude, What is 34 of this" {
		t.Fatal(n, err)
	}
	if b, _ := os.ReadFile(filepath.Join(to, n, "in", "list.csv")); string(b) != "two" {
		t.Fatal("not copied")
	}
	d.list[0].Made = []string{"../job.json"}
	if _, err := d.Path("a", "other"); err == nil {
		t.Fatal("a name that isn't the job's")
	}
}
