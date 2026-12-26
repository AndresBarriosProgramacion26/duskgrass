package versions

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func write(t *testing.T, path, text string, at int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	when := time.Date(2030, 1, 1, 0, at, 0, 0, time.UTC)
	os.Chtimes(path, when, when)
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func versionsOf(s *Store, path string) []Version {
	for _, f := range s.List(filepath.Base(path), 10) {
		if f.Path == path {
			return f.Versions
		}
	}
	return nil
}

func TestOverwrittenAndDeletedComeBack(t *testing.T) {
	mine, store := t.TempDir(), t.TempDir()
	prices, letter := filepath.Join(mine, "prices.csv"), filepath.Join(mine, "sub", "letter.txt")
	write(t, prices, "paper,120", 1)
	write(t, letter, "first draft", 1)
	write(t, filepath.Join(mine, "node_modules", "x.js"), "not mine", 1)
	write(t, filepath.Join(mine, "~$prices.csv"), "a lock", 1)
	s := New(store)
	s.Scan([]string{mine}, nil, nil)
	if n := len(s.List("", 10)); n != 2 {
		t.Fatal("kept", n)
	}
	write(t, prices, "", 2) // something spoils it
	s.Scan([]string{mine}, nil, nil)
	write(t, letter, "the good second draft", 3)
	s.Scan([]string{mine}, nil, nil)

	s = New(store) // as after a restart
	v := versionsOf(s, prices)
	if len(v) != 2 {
		t.Fatal(v)
	}
	if err := s.Restore(v[1].ID); err != nil {
		t.Fatal(err)
	}
	if read(t, prices) != "paper,120" || read(t, letter) != "the good second draft" {
		t.Fatal("wrong contents after going back")
	}
	if got := versionsOf(s, prices); len(got) != 2 && len(got) != 3 {
		t.Fatal(got)
	}
	if err := s.Restore(v[0].ID); err != nil || read(t, prices) != "" {
		t.Fatal("going back can't be taken back", err)
	}

	os.RemoveAll(filepath.Dir(letter))
	l := s.List("letter", 10)
	if len(l) != 1 || !l[0].Gone {
		t.Fatal(l)
	}
	if err := s.Restore(l[0].Versions[0].ID); err != nil || read(t, letter) != "the good second draft" {
		t.Fatal(err)
	}
}

func TestUnchangedIsNotCopiedAgain(t *testing.T) {
	mine, s := t.TempDir(), New(t.TempDir())
	a := filepath.Join(mine, "a.txt")
	write(t, a, "same", 1)
	for i, want := range []bool{true, false} {
		if made, err := s.Keep(a); made != want || err != nil {
			t.Fatal(i, made, err)
		}
	}
	write(t, a, "same", 2) // touched, not changed
	if made, _ := s.Keep(a); made {
		t.Fatal("copied an unchanged file")
	}
}

func TestLimitsKeepTheNewest(t *testing.T) {
	mine, s := t.TempDir(), New(t.TempDir())
	s.Each, s.All = 1000, 100 // each packed copy here is some 30 bytes
	a, big := filepath.Join(mine, "a.txt"), filepath.Join(mine, "big.bin")
	write(t, big, string(make([]byte, 2000)), 1)
	if _, err := s.Keep(big); !errors.Is(err, ErrLarge) {
		t.Fatal(err)
	}
	for i := range 6 {
		write(t, a, "version "+string(rune('a'+i)), i)
		if _, err := s.Keep(a); err != nil {
			t.Fatal(i, err)
		}
	}
	v := versionsOf(s, a)
	if len(v) == 0 || len(v) >= 6 || s.used > s.All {
		t.Fatal(len(v), s.used)
	}
	if err := s.Restore(v[len(v)-1].ID); err != nil {
		t.Fatal(err)
	}
}

func TestDamagedCopyChangesNothing(t *testing.T) {
	mine, s := t.TempDir(), New(t.TempDir())
	a := filepath.Join(mine, "a.txt")
	write(t, a, "one", 1)
	s.Keep(a)
	write(t, a, "two", 2)
	v := versionsOf(s, a)[0]
	os.WriteFile(s.blob(v.sum), []byte("rubbish"), 0o600)
	if err := s.Restore(v.ID); err == nil || read(t, a) != "two" {
		t.Fatal(err, read(t, a))
	}
	if err := s.Clear(); err != nil || len(s.List("", 10)) != 0 {
		t.Fatal(err)
	}
}
