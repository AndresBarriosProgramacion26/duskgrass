package tidy

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const sample = "---\ntitle: Sample\nstatus: unverified\nas_of: 2001-01-01\n---\nThe status: stays in the text.\n---\nupdated: too\n"

func repoWith(t *testing.T, text string) (home string) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no shell here")
	}
	home = t.TempDir()
	os.MkdirAll(filepath.Join(home, "kb", "made"), 0o755)
	os.WriteFile(filepath.Join(home, "kb", "made", "page.md"), []byte(text), 0o644)
	for _, a := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-qm", "x"}} {
		c := exec.Command("git", a...)
		c.Dir = filepath.Join(home, "kb")
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
	}
	return home
}

func run(t *testing.T, home, what, seen string) error {
	s, err := Script(what, "kb", "made/page", []byte(seen), "2002-03-04")
	if err != nil {
		t.Fatal(err)
	}
	c := exec.Command("sh", "-s")
	c.Stdin, c.Env = strings.NewReader(s), append(os.Environ(), "HOME="+home)
	out, err := c.CombinedOutput()
	if err != nil {
		t.Fatal(string(out), err)
	}
	return Read(string(out))
}

func text(t *testing.T, home, p string) string {
	b, err := os.ReadFile(filepath.Join(home, "kb", p))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestChecked(t *testing.T) {
	home := repoWith(t, sample)
	if err := run(t, home, Checked, sample); err != nil {
		t.Fatal(err)
	}
	want := "---\ntitle: Sample\nstatus: verified\nas_of: 2002-03-04\nupdated: 2002-03-04\n---\nThe status: stays in the text.\n---\nupdated: too\n"
	if got := text(t, home, "made/page.md"); got != want {
		t.Fatalf("got %q", got)
	}
}

func TestRetire(t *testing.T) {
	home := repoWith(t, sample)
	if err := run(t, home, Retire, sample); err != nil {
		t.Fatal(err)
	}
	got := text(t, home, "imported/retired/page.md")
	if !strings.HasPrefix(got, "---\ntitle: Sample\n") || !strings.Contains(got, "> Retired 2002-03-04") || !strings.HasSuffix(got, "updated: too\n") {
		t.Fatalf("got %q", got)
	}
	if _, err := os.Stat(filepath.Join(home, "kb", "made", "page.md")); err == nil {
		t.Fatal("still there")
	}
}

func TestNothingChanges(t *testing.T) {
	home := repoWith(t, sample)
	if err := run(t, home, Retire, "another copy"); err == nil || text(t, home, "made/page.md") != sample {
		t.Fatal("a changed page was touched", err)
	}
	for _, id := range []string{"made/page'; rm -rf x", "../kb/page", "made", "made/..", "a/b/c", "made/$(x)"} {
		if _, err := Script(Checked, "kb", id, nil, "2002-03-04"); err == nil {
			t.Error("passed", id)
		}
	}
	for _, dir := range []string{"", "/etc", "a/../b", "kb;x"} {
		if _, err := Script(Checked, dir, "made/page", nil, "2002-03-04"); err == nil {
			t.Error("passed", dir)
		}
	}
	if Read("") == nil {
		t.Error("silence is not done")
	}
}
