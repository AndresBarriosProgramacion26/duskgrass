package setup

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDownload(t *testing.T) {
	for name, want := range map[string]bool{"Duskgrass-Setup.exe": true, "duskgrass-setup (1).exe": true, "Duskgrass.exe": false, "Duskgrass-Setup.exe.txt": false} {
		if Download(name) != want {
			t.Error(name)
		}
	}
}

func TestPutKeepsTheOldOne(t *testing.T) {
	down, dir := t.TempDir(), filepath.Join(t.TempDir(), "Duskgrass")
	read := func(p string) string { b, _ := os.ReadFile(p); return string(b) }
	install := func(content string) string {
		from := filepath.Join(down, "download.exe")
		if err := os.WriteFile(from, []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
		to, err := Put(from, dir)
		if err != nil {
			t.Fatal(err)
		}
		return to
	}
	exe, good := install("one"), filepath.Join(dir, "Duskgrass-good.exe")
	if read(exe) != "one" || read(good) != "" {
		t.Fatal("a first install is just the program")
	}
	install("two")
	if read(exe) != "two" || read(good) != "one" {
		t.Fatal("an update keeps the one before it")
	}
	install("three")
	if read(good) != "one" {
		t.Fatal("a good copy that is there is not overwritten by one that never proved itself")
	}
	if _, err := Put(exe, dir); err != nil || read(exe) != "three" {
		t.Fatal("installing itself changes nothing", err)
	}
}

func TestOwnAndInstalled(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"Duskgrass.exe", "Duskgrass-good.exe", "notes.txt"} {
		os.WriteFile(filepath.Join(dir, n), nil, 0o600)
	}
	if got := Own(dir); len(got) != 2 {
		t.Fatal("only its own files:", got)
	}
	if !Installed(filepath.Join(dir, "duskgrass.EXE"), dir) || Installed(filepath.Join(dir, "other.exe"), dir) || Installed(filepath.Join(t.TempDir(), "Duskgrass.exe"), dir) {
		t.Fatal("only its own programs in its own folder")
	}
}
