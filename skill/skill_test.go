package skill

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, root, file, text string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(file))
	os.MkdirAll(filepath.Dir(p), 0o700)
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

const quote = "---\nname: quotes\ndescription: |\n  Write a price quote.\n  Use when a customer asks what it costs.\nlicense: MIT\n---\n\nList each item with its price.\n"

func TestReadAndFind(t *testing.T) {
	root := t.TempDir()
	write(t, root, "quotes/SKILL.md", strings.ReplaceAll(quote, "\n", "\r\n"))
	write(t, root, "quotes/references/rates.md", "Day rate 100")
	write(t, root, "group/inner/SKILL.md", "---\nname: inner\ndescription: One deeper\n---\nHello")
	write(t, root, "broken/SKILL.md", "no header")
	l := Find(root, filepath.Join(root, "missing"))
	if len(l) != 2 || l[0].Name != "inner" || l[1].Name != "quotes" {
		t.Fatalf("found %v", l)
	}
	s := l[1]
	if s.About != "Write a price quote. Use when a customer asks what it costs." || s.Runs || s.License != "MIT" {
		t.Fatalf("%+v", s)
	}
	if body, _ := s.Text(""); body != "List each item with its price." {
		t.Fatalf("body %q", body)
	}
	if r, err := s.Text("references/rates.md"); err != nil || r != "Day rate 100" {
		t.Fatal(r, err)
	}
	for _, bad := range []string{"../broken/SKILL.md", "references/../../broken/SKILL.md", "/etc/passwd"} {
		if _, err := s.Text(bad); err == nil {
			t.Fatal("read " + bad)
		}
	}
	// any change at all, a new file among them, gives another fingerprint
	write(t, root, "quotes/scripts/send.py", "print()")
	if again, _ := Read(s.Dir); !again.Runs || again.Hash == s.Hash {
		t.Fatal("a change was not noticed")
	}
}

func TestRefused(t *testing.T) {
	for name, text := range map[string]string{
		"no description": "---\nname: a\n---\nx",
		"bad name":       "---\nname: A B\ndescription: d\n---\nx",
		"no end":         "---\nname: a\ndescription: d\n",
		"too large":      "---\nname: a\ndescription: d\n---\n" + strings.Repeat("x", mostMain),
	} {
		root := t.TempDir()
		write(t, root, "SKILL.md", text)
		if _, err := Read(root); err == nil {
			t.Error(name + " was taken")
		}
	}
	root := t.TempDir()
	write(t, root, "SKILL.md", quote)
	if os.Symlink(os.Args[0], filepath.Join(root, "link")) == nil {
		if _, err := Read(root); err == nil {
			t.Error("a link was taken")
		}
	}
}

func TestLongTextAndID(t *testing.T) {
	root := t.TempDir()
	write(t, root, "SKILL.md", "---\nname: a\ndescription: d\n---\n"+strings.Repeat("é", MostText))
	s, err := Read(root)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := s.Text(""); err != nil || len(b) > MostText+100 || !strings.HasSuffix(b, "too long]") {
		t.Fatal(len(b), err)
	}
	long := strings.Repeat("a", 64)
	if len(ID(long)) > 34 || ID(long) == ID(long[:63]) || ID("pdf") != "skill-pdf" || ID("9-lives") != "skill-9-lives" {
		t.Fatal(ID(long))
	}
}
