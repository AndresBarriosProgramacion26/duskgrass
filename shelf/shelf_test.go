package shelf

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestHideShowAndOpened(t *testing.T) {
	b := &Book{Path: filepath.Join(t.TempDir(), "me", "library.json")}
	if d := b.Read(); len(d.Hidden) != 0 || len(d.Opened) != 0 {
		t.Fatal("a new book is not empty", d)
	}
	for _, err := range []error{b.Hide("game:730"), b.Hide("game:730"), b.Hide("app:Example"), b.Opened("app:Example", 5), b.Show("app:Example")} {
		if err != nil {
			t.Fatal(err)
		}
	}
	d := b.Read()
	if len(d.Hidden) != 1 || d.Hidden[0] != "game:730" || d.Opened["app:Example"] != 5 {
		t.Fatal(d)
	}
	for i := range mostOpened + 5 {
		b.Opened("game:"+strconv.Itoa(i+1), int64(i+10))
	}
	if d := b.Read(); len(d.Opened) != mostOpened || d.Opened["app:Example"] != 0 {
		t.Fatal("the oldest are not dropped", len(d.Opened))
	}
	if err := b.ForgetOpened(); err != nil || len(b.Read().Opened) != 0 || len(b.Read().Hidden) != 1 {
		t.Fatal("forgetting what was opened", err, b.Read())
	}
	for _, bad := range []string{"", "game:", "file:C:\\x", "app:a\nb"} {
		if b.Hide(bad) == nil {
			t.Error("took", strconv.Quote(bad))
		}
	}
}

func TestFillAndUndo(t *testing.T) {
	b := &Book{Path: filepath.Join(t.TempDir(), "library.json")}
	for _, err := range []error{b.Fill("game:620"), b.Fill("game:620"), b.Fill("game:400"), b.Unfill("game:620")} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if d := b.Read(); len(d.Filled) != 1 || d.Filled[0] != "game:400" {
		t.Fatal(d.Filled)
	}
	if b.Fill("app:Example") == nil {
		t.Fatal("apps are not looked up")
	}
	if err := b.UnfillAll(); err != nil || len(b.Read().Filled) != 0 {
		t.Fatal(err, b.Read())
	}
}

func TestADamagedListIsNotWrittenOver(t *testing.T) {
	p := filepath.Join(t.TempDir(), "library.json")
	os.WriteFile(p, []byte("{half"), 0o600)
	b := &Book{Path: p}
	if b.Hide("game:1") == nil {
		t.Fatal("wrote over it")
	}
	if raw, _ := os.ReadFile(p); string(raw) != "{half" {
		t.Fatal(string(raw))
	}
}

func TestCover(t *testing.T) {
	steam := t.TempDir()
	put := func(parts ...string) string {
		p := filepath.Join(append([]string{steam, "appcache", "librarycache"}, parts...)...)
		os.MkdirAll(filepath.Dir(p), 0o700)
		os.WriteFile(p, []byte("jpg"), 0o600)
		return p
	}
	want := map[string]string{"1": put("1_library_600x900.jpg"), "2": put("2", "library_600x900.jpg"), "3": put("3", "abc123", "library_capsule.jpg")}
	for id, p := range want {
		if got, ok := Cover(steam, id); !ok || got != p {
			t.Error(id, got, ok)
		}
	}
	for _, id := range []string{"4", "", "..", `1\..`, "12345678901"} {
		if _, ok := Cover(steam, id); ok {
			t.Error("found a cover for", id)
		}
	}
}
