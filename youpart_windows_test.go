package main

import (
	"bytes"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"field/clip"
)

// The whole way with a made-up export and a made-up list of leaks. Nothing is opened and nothing leaves.
func TestYourProfileFromExportToLetter(t *testing.T) {
	was, wasFiles, wasOpen, wasLeaks := apart, signInFiles, youOpen, leakList
	apart = "-you"
	os.Remove(youFile())
	t.Cleanup(func() { os.Remove(youFile()); apart, signInFiles, youOpen, leakList = was, wasFiles, wasOpen, wasLeaks })
	file := filepath.Join(t.TempDir(), "passwords.csv")
	os.WriteFile(file, []byte("name,url,username,password\nGoogle,https://accounts.google.com,a@example.com,hunter2hunter2\nShop,https://shop.example,a@example.com,hunter2hunter2\n"), 0o600)
	signInFiles = func() []string { return []string{file} }
	var opened []string
	youOpen = func(s string) error { opened = append(opened, s); return nil }
	leakList = func() ([]byte, error) {
		return []byte(`[{"Domain":"shop.example","BreachDate":"2025-01-02","DataClasses":["Passwords"]}]`), nil
	}

	if _, _, err := importPlan(nil, `C:\somewhere\else.csv`); err == nil {
		t.Fatal("read a file that was not offered")
	}
	q, run, err := importPlan(nil, file)
	if err != nil || q.Yes != "Read them" {
		t.Fatal(q, err)
	}
	if p, _ := readProfile(); len(p.Accounts) != 0 {
		t.Fatal("read before the yes")
	}
	if err := run(); err != nil {
		t.Fatal(err)
	}
	_, run, _ = leaksPlan(nil, "")
	if err := run(); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(youFile())
	if strings.Contains(string(b), "hunter2") {
		t.Fatal("a password is in the file")
	}
	v, err := shownYou()
	if err != nil || len(v.Accounts) != 2 || v.Accounts[0].Name != "Shop" || v.Accounts[0].Breached == "" || v.Accounts[0].Shared != 1 {
		t.Fatal(v.Accounts, err)
	}
	g := v.Accounts[1]
	if !g.Page && !g.Mail {
		t.Fatal("nothing is known about leaving google.com", g)
	}
	if g.Mail {
		if err := youWrite(g.ID + " erasure"); err != nil || !strings.HasPrefix(opened[len(opened)-1], "mailto:") {
			t.Fatal(err, opened)
		}
		v, _ = shownYou()
		if len(v.Requests) != 1 || !v.Requests[0].Sent.IsZero() {
			t.Fatal("a letter counts as sent only when the person says so", v.Requests)
		}
	}

	// a picture with a note in it
	var pic bytes.Buffer
	jpeg.Encode(&pic, image.NewGray(image.Rect(0, 0, 8, 8)), nil)
	at := filepath.Join(t.TempDir(), "beach.jpg")
	os.WriteFile(at, append([]byte("\xff\xd8\xff\xfe\x00\x0aSECRET.."), pic.Bytes()[2:]...), 0o600)
	for range 2 {
		if err := cleanPhoto(`"` + at + `"`); err != nil {
			t.Fatal(err)
		}
	}
	clean, err := os.ReadFile(filepath.Join(filepath.Dir(at), "beach (clean).jpg"))
	if err != nil || bytes.Contains(clean, []byte("SECRET")) {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(at), "beach (clean) 2.jpg")); err != nil {
		t.Fatal("a second copy went over the first")
	}
	if cleanPhoto("relative.jpg") == nil {
		t.Fatal("took a path that is not full")
	}

	clip.Put("https://example.com/x?utm_source=a&id=1", false)
	if err := cleanLink(""); err != nil {
		t.Fatal(err)
	}
	if s, _ := clip.Read(); s != "https://example.com/x?id=1" {
		t.Fatal(s)
	}
}
