package fetch

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

var whole = bytes.Repeat([]byte("duskgrass "), 100_000)

func manager(t *testing.T) *Manager {
	d := t.TempDir()
	return &Manager{Dir: filepath.Join(d, "Downloads"), State: filepath.Join(d, "downloads.json"), Wait: time.Millisecond}
}

// halves serves the file, but breaks the first n connections off in the middle.
func halves(t *testing.T, breaks int32, etag *string) (*httptest.Server, *atomic.Int32) {
	var asked, ranged atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", *etag)
		if r.Header.Get("Range") != "" {
			ranged.Add(1)
		}
		if asked.Add(1) <= breaks {
			w.Header().Set("Content-Length", strconv.Itoa(len(whole)))
			w.Write(whole[:len(whole)/3])
			w.(http.Flusher).Flush()
			panic(http.ErrAbortHandler)
		}
		http.ServeContent(w, r, "a.bin", time.Time{}, bytes.NewReader(whole))
	}))
	t.Cleanup(s.Close)
	return s, &ranged
}

func same(t *testing.T, file string) {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(b, whole) {
		t.Fatal("not the file", len(b), err)
	}
}

func TestCarriesOnAfterABreak(t *testing.T) {
	tag := `"one"`
	s, ranged := halves(t, 1, &tag)
	m := manager(t)
	to, err := m.Get(context.Background(), s.URL+"/a.bin?token=secret", func(int64, int64) {})
	if err != nil {
		t.Fatal(err)
	}
	same(t, to)
	if ranged.Load() == 0 {
		t.Error("it started again from nothing")
	}
	if _, ok := m.Unfinished(s.URL + "/a.bin?token=secret"); ok {
		t.Error("still in the list")
	}
}

func TestStoppedThenAskedAgain(t *testing.T) {
	tag := `"one"`
	s, ranged := halves(t, 0, &tag)
	m := manager(t)
	ctx, stop := context.WithCancel(context.Background())
	if _, err := m.Get(ctx, s.URL+"/a.bin", func(int64, int64) { stop() }); err == nil {
		t.Fatal("it was not stopped")
	}
	p, ok := m.Unfinished(s.URL + "/a.bin")
	if !ok || filepath.Base(p.File) != "a.bin.crdownload" {
		t.Fatal("no unfinished file", p)
	}
	if q, ok := m.Unfinished("a.bin.crdownload"); !ok || q.URL != p.URL {
		t.Error("not found by its file")
	}
	to, err := m.Get(context.Background(), p.URL, func(int64, int64) {})
	if err != nil {
		t.Fatal(err)
	}
	same(t, to)
	if ranged.Load() != 1 {
		t.Error("ranges asked", ranged.Load())
	}
}

func TestAChangedFileStartsAgain(t *testing.T) {
	tag := `"one"`
	s, _ := halves(t, 0, &tag)
	m := manager(t)
	ctx, stop := context.WithCancel(context.Background())
	m.Get(ctx, s.URL+"/a.bin", func(int64, int64) { stop() })
	p, _ := m.Unfinished(s.URL + "/a.bin")
	os.WriteFile(p.File, []byte("the old file's beginning"), 0o644)
	tag = `"two"`
	to, err := m.Get(context.Background(), p.URL, func(int64, int64) {})
	if err != nil {
		t.Fatal(err)
	}
	same(t, to)
}

func TestNeverWritesOverAndRefusesPages(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/page" {
			w.Header().Set("Content-Type", "text/html")
		}
		if r.URL.Path == "/gone" {
			w.WriteHeader(404)
			return
		}
		w.Write([]byte("new"))
	}))
	defer s.Close()
	m := manager(t)
	os.MkdirAll(m.Dir, 0o755)
	os.WriteFile(filepath.Join(m.Dir, "a.txt"), []byte("mine"), 0o644)
	to, err := m.Get(context.Background(), s.URL+"/a.txt", func(int64, int64) {})
	if err != nil || filepath.Base(to) == "a.txt" {
		t.Fatal(to, err)
	}
	if b, _ := os.ReadFile(filepath.Join(m.Dir, "a.txt")); string(b) != "mine" {
		t.Error("written over")
	}
	for _, path := range []string{"/page", "/gone"} {
		if _, err := m.Get(context.Background(), s.URL+path, func(int64, int64) {}); err == nil {
			t.Error(path, "was taken")
		}
	}
	if l, _ := os.ReadDir(m.Dir); len(l) != 2 {
		t.Error("left behind", l)
	}
}

func TestNamesAndAddresses(t *testing.T) {
	u, _ := url.Parse("https://example.com/files/report.pdf?x=1")
	for disposition, want := range map[string]string{
		"": "report.pdf", `attachment; filename="..\..\evil.exe"`: "evil.exe", `attachment; filename="CON.txt"`: "_CON.txt",
		`attachment; filename="a<b>:c.txt"`: "abc.txt", "attachment; filename*=UTF-8''photo%E2%80%AEgpj.exe": "photogpj.exe",
	} {
		if got := Name(disposition, u, ""); got != want {
			t.Error(disposition, got)
		}
	}
	if n := Safe(strings.Repeat("a", 400) + ".zip"); len(n) != 150 || !strings.HasSuffix(n, ".zip") {
		t.Error(n)
	}
	for _, bad := range []string{"file:///c:/x", "ftp://a/b", "https://me:pw@host/x", "not an address", "javascript:alert(1)"} {
		if _, err := Address(bad); err == nil {
			t.Error("taken", bad)
		}
	}
}
