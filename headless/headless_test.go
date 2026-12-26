package headless

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// The test program stands in for Tailscale and for Ollama's server, so that both are driven the way the real ones are.
func TestMain(t *testing.M) {
	switch os.Getenv("STAND_IN") {
	case "tailscale":
		f, _ := os.OpenFile(os.Getenv("SAID"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		fmt.Fprintln(f, strings.Join(os.Args[1:], " "))
		f.Close()
		if os.Args[1] == "status" {
			fmt.Print(`{"BackendState":"Running","Peer":{"b":{"HostName":"server","OS":"linux","Online":true},"a":{"HostName":"old\nlaptop","OS":"windows","Online":false}}}`)
		}
		if os.Args[1] == "down" {
			fmt.Fprintln(os.Stderr, "Access denied: example")
			os.Exit(1)
		}
		os.Exit(0)
	case "ollama":
		http.ListenAndServe(os.Getenv("ADDRESS"), ollama(nil))
		os.Exit(1)
	}
	os.Exit(t.Run())
}

func ollama(posts *[]string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/version":
			io.WriteString(w, `{"version":"0"}`)
		case "/api/ps":
			io.WriteString(w, `{"models":[{"name":"example:8b","size_vram":5368709120}]}`)
		case "/api/tags":
			io.WriteString(w, `{"models":[{"name":"example:8b","size":4900000000},{"name":"tiny:1b","size":700000000}]}`)
		case "/api/generate":
			b, _ := io.ReadAll(r.Body)
			if posts != nil {
				*posts = append(*posts, string(b))
			}
			io.WriteString(w, `{"done":true}`)
		default:
			http.NotFound(w, r)
		}
	})
}

func manager(t *testing.T) *Manager {
	l, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	k := &Own{}
	m := &Manager{Programs: l, Keeper: k, Folders: map[string]func() string{}}
	t.Cleanup(k.Close)
	return m
}

func (m *Manager) program(id string) *Program {
	i := slices.IndexFunc(m.Programs, func(p Program) bool { return p.ID == id })
	return &m.Programs[i]
}

var ctx = context.Background()

func (m *Manager) keeper() *Own { return m.Keeper.(*Own) }

func TestDescriptions(t *testing.T) {
	m := manager(t)
	if len(m.Programs) != 4 {
		t.Fatal(len(m.Programs))
	}
	for _, bad := range []string{
		`{"id":"x","name":"X","exe":"x","talk":"web","url":"http://example.com","abilities":[{"id":"a","says":"s","label":"l","level":"runs"}]}`,
		`{"id":"x","name":"X","exe":"x","talk":"command","abilities":[{"id":"a","says":"s","label":"l","level":"asks"}]}`,
		`{"id":"x","name":"X","exe":"x","talk":"command","abilities":[{"id":"a","says":"s","label":"l","level":"runs","takes":{"match":".*"}}]}`,
		`{"id":"x","name":"X","exe":"x","talk":"web","url":"http://127.0.0.1:1","abilities":[{"id":"a","says":"s","label":"l","level":"reads","show":{"title":"t"},"steps":[{"post":"/x"}]}]}`,
		`{"id":"x","name":"X","exe":"x","talk":"command","abilities":[{"id":"a","says":"s","label":"l","level":"reads","show":{"title":"t","buttons":["gone"]}}]}`,
		`{"id":"x","name":"X","talk":"none","start":{"entry":"..\\\\x.lnk","drive":"X","keep":true},"abilities":[{"id":"a","says":"s","label":"l","level":"runs"}]}`,
		`{"id":"x","name":"X","talk":"none","start":{"entry":"x.exe","drive":"X","keep":true},"abilities":[{"id":"a","says":"s","label":"l","level":"runs"}]}`,
		`{"id":"x","name":"X","talk":"none","start":{"entry":"x.lnk","drive":"X"},"abilities":[{"id":"a","says":"s","label":"l","level":"runs"}]}`,
		`{"id":"x","name":"X","talk":"none","start":{"entry":"x.lnk","keep":true},"abilities":[{"id":"a","says":"s","label":"l","level":"runs"}]}`,
		`{"id":"x","name":"X","talk":"none","start":{"entry":"x.lnk","drive":"X","keep":true},"abilities":[{"id":"a","says":"s","label":"l","level":"runs","quits":true}]}`,
	} {
		if _, err := parse([]byte(bad)); err == nil {
			t.Error("taken:", bad)
		}
	}
}

func TestCommandLine(t *testing.T) {
	m := manager(t)
	said := filepath.Join(t.TempDir(), "said")
	t.Setenv("STAND_IN", "tailscale")
	t.Setenv("SAID", said)
	m.Find = func(Program) string { return os.Args[0] }
	c, err := m.Do(ctx, "tailscale", "status", "")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Tailscale: Connected", "old laptop (windows · Offline)", "server (linux · Online)"}
	if !slices.Equal(c.Lines(), want) || len(c.Buttons) != 1 || c.Buttons[0].Do != "tailscale-disconnect" {
		t.Fatalf("%q %+v", c.Lines(), c.Buttons)
	}
	if c, err = m.Do(ctx, "tailscale", "connect", ""); err != nil || c.Title != "The private network is connected" {
		t.Fatal(c, err)
	}
	if _, err = m.Do(ctx, "tailscale", "disconnect", ""); err == nil || err.Error() != "Access denied: example" {
		t.Fatal(err)
	}
	if _, err = m.Do(ctx, "tailscale", "status", "--extra"); err != ErrArg {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(said)
	if string(b) != "status --json\nup --timeout=20s\ndown\n" {
		t.Fatalf("%q", b)
	}
}

func freeAddress(t *testing.T) string {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

func TestWebAlreadyRunning(t *testing.T) {
	m := manager(t)
	var posts []string
	s := httptest.NewServer(ollama(&posts))
	defer s.Close()
	m.program("ollama").URL = s.URL
	m.Find = func(Program) string { return os.Args[0] }
	c, err := m.Do(ctx, "ollama", "loaded", "")
	if err != nil || len(c.Rows) != 1 || c.Rows[0].Detail != "5.0 GB on the graphics card" || c.Rows[0].Buttons[0] != (Button{Label: "Free the memory", Do: "ollama-free", Name: "example:8b"}) {
		t.Fatalf("%+v %v", c, err)
	}
	if _, err = m.Do(ctx, "ollama", "free", "example:8b"); err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	json.Unmarshal([]byte(posts[0]), &body)
	if body["model"] != "example:8b" || body["keep_alive"] != 0.0 {
		t.Fatal(posts)
	}
	for _, bad := range []string{"", "-rf", "a b", `a"b`} {
		if _, err := m.Do(ctx, "ollama", "free", bad); err != ErrArg {
			t.Error(bad, err)
		}
	}
	m.keeper().Tidy(ctx, time.Now().Add(time.Hour))
	if m.Keeper.Running("ollama") || !answers(ctx, *m.program("ollama")) {
		t.Fatal("one it did not start must be left alone")
	}
}

func TestWebStartedAndStopped(t *testing.T) {
	m := manager(t)
	address := freeAddress(t)
	t.Setenv("STAND_IN", "ollama")
	t.Setenv("ADDRESS", address)
	p := m.program("ollama")
	p.URL = "http://" + address
	m.Find = func(Program) string { return os.Args[0] }
	c, err := m.Do(ctx, "ollama", "loaded", "")
	if err != nil || m.Keeper.Running("ollama") || !strings.Contains(c.Title, "not running") || len(c.Buttons) != 1 {
		t.Fatalf("looking must not start it: %+v %v", c, err)
	}
	if c, err = m.Do(ctx, "ollama", "models", ""); err != nil || len(c.Rows) != 2 || !m.Keeper.Running("ollama") {
		t.Fatalf("%+v %v", c, err)
	}
	m.keeper().Tidy(ctx, time.Now().Add(time.Hour)) // a model is in memory
	if !m.Keeper.Running("ollama") {
		t.Fatal("stopped while busy")
	}
	p.Start.Busy = nil
	m.keeper().Tidy(ctx, time.Now().Add(2*time.Hour))
	if m.Keeper.Running("ollama") || answers(ctx, *p) {
		t.Fatal("still running after its idle time")
	}
}

func TestNothingStartsDuringAGame(t *testing.T) {
	m := manager(t)
	m.keeper().Not = func() error { return errors.New("a game") }
	m.program("ollama").URL = "http://" + freeAddress(t)
	m.Find = func(Program) string { return os.Args[0] }
	if _, err := m.Do(ctx, "ollama", "models", ""); err == nil || err.Error() != "a game" || m.Keeper.Running("ollama") {
		t.Fatal(err)
	}
}

func TestManyAskOneStart(t *testing.T) {
	m := manager(t)
	t.Setenv("STAND_IN", "ollama")
	t.Setenv("ADDRESS", freeAddress(t))
	m.program("ollama").URL = "http://" + os.Getenv("ADDRESS")
	m.Find = func(Program) string { return os.Args[0] }
	var starts atomic.Int32
	m.keeper().Prepare = func(*exec.Cmd) { starts.Add(1) }
	var all sync.WaitGroup
	for range 20 {
		all.Go(func() {
			if err := m.Wake(ctx, "ollama"); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()
	if n := starts.Load(); n != 1 || !m.Keeper.Running("ollama") {
		t.Fatalf("started %d times", n)
	}
	m.Keeper.Stop("ollama")
	if err := m.Wake(ctx, "ollama"); err != nil || starts.Load() != 2 {
		t.Fatal("it was stopped, so it starts again at once", err)
	}
}

func TestShortcut(t *testing.T) {
	m := manager(t)
	k := m.keeper()
	var there atomic.Bool
	var opened atomic.Int32
	k.Drive = func(label string) bool { return label == "VPS" && there.Load() }
	k.Entry = func(name string) error {
		if name != "VPS Drive.lnk" {
			t.Error(name)
		}
		opened.Add(1)
		return nil
	}
	short, end := context.WithTimeout(ctx, 300*time.Millisecond)
	defer end()
	if _, err := m.Do(short, "vps", "connect", ""); err == nil || !strings.Contains(err.Error(), "not answered yet") {
		t.Fatal(err)
	}
	time.AfterFunc(300*time.Millisecond, func() { there.Store(true) }) // it was only slow
	if c, err := m.Do(ctx, "vps", "connect", ""); err != nil || c.Title != "The server's drive is connected" || opened.Load() != 1 {
		t.Fatal(c.Title, err, opened.Load())
	}
	k.Tidy(ctx, time.Now().Add(time.Hour))
	k.Close()
	if m.Do(ctx, "vps", "connect", ""); opened.Load() != 1 {
		t.Fatal("it is there, so nothing is opened")
	}
	there.Store(false)
	k.Not = func() error { return errors.New("a game") }
	if _, err := m.Do(ctx, "vps", "connect", ""); err == nil || opened.Load() != 1 {
		t.Fatal("opened during a game", err)
	}
}

func TestPicking(t *testing.T) {
	m := manager(t)
	dir := t.TempDir()
	for _, n := range []string{"Example Band/Second Record/02 Rain.mp3", "Example Band/First/01 Dawn.flac", "other.txt", "Rain.m3u"} {
		os.MkdirAll(filepath.Join(dir, filepath.Dir(n)), 0o700)
		os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o600)
	}
	m.Folders["music"] = func() string { return dir }
	f := m.program("music").Abilities[0].Takes.Files
	for words, n := range map[string]int{"rain": 1, "example band": 2, "everything": 2, "band dawn": 1} {
		l, err := m.pick(f, words)
		if err != nil || len(l) != n {
			t.Error(words, l, err)
		}
	}
	for _, words := range []string{"", "m3u", "../..", "nothing"} {
		if l, err := m.pick(f, words); err == nil {
			t.Error(words, l)
		}
	}
}

// tone writes a silent sound file of some seconds.
func tone(t *testing.T, path string, seconds int) {
	const rate = 8000
	n := rate * seconds
	le := func(v, b int) (s []byte) {
		for range b {
			s, v = append(s, byte(v)), v>>8
		}
		return s
	}
	w := slices.Concat([]byte("RIFF"), le(36+n, 4), []byte("WAVEfmt "), le(16, 4), le(1, 2), le(1, 2), le(rate, 4), le(rate, 4), le(1, 2), le(8, 2), []byte("data"), le(n, 4))
	s := make([]byte, n)
	for i := range s {
		s[i] = 128
	}
	if err := os.WriteFile(path, append(w, s...), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The real mpv, with no sound device: started when asked to play, driven over its pipe, and gone again.
func TestRealPlayer(t *testing.T) {
	exe, err := exec.LookPath("mpv")
	if err != nil || runtime.GOOS == "windows" {
		t.Skip("mpv is not here")
	}
	m := manager(t)
	dir, sockets := t.TempDir(), t.TempDir()
	tone(t, filepath.Join(dir, "01 first.wav"), 60)
	tone(t, filepath.Join(dir, "02 second.wav"), 60)
	m.Folders["music"] = func() string { return dir }
	m.Find = func(Program) string { return exe }
	m.keeper().Pipe = func(name string) string { return filepath.Join(sockets, name[:12]) }
	m.Dial = func(a string) (Conn, error) { return net.Dial("unix", a) }
	m.keeper().Dial = m.Dial
	p := m.program("music")
	p.Start.Args = append(p.Start.Args, "--ao=null")
	if c, err := m.Do(ctx, "music", "now", ""); err != nil || c.Title != "Nothing is playing" || m.Keeper.Running("music") {
		t.Fatalf("%+v %v", c, err)
	}
	if _, err := m.Do(ctx, "music", "play", "nothing"); err == nil || m.Keeper.Running("music") {
		t.Fatal("started for nothing", err)
	}
	started := time.Now()
	if _, err := m.Do(ctx, "music", "play", "everything"); err != nil {
		t.Fatal(err)
	}
	t.Log("started and playing in", time.Since(started).Round(time.Millisecond))
	now := func(want string) Card {
		var c Card
		for range 100 {
			c, _ = m.Do(ctx, "music", "now", "")
			if c.Title+" | "+c.Note == want {
				return c
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("want %q, got %+v", want, c)
		return c
	}
	if c := now("01 first.wav | Playing · 1 of 2"); len(c.Buttons) != 3 {
		t.Fatal(c.Buttons)
	}
	if _, err := m.Do(ctx, "music", "next", ""); err != nil {
		t.Fatal(err)
	}
	now("02 second.wav | Playing · 2 of 2")
	if _, err := m.Do(ctx, "music", "pause", ""); err != nil {
		t.Fatal(err)
	}
	now("02 second.wav | Paused · 2 of 2")
	m.keeper().Tidy(ctx, time.Now().Add(time.Hour))
	if !m.Keeper.Running("music") {
		t.Fatal("stopped while a song was loaded")
	}
	if c, err := m.Do(ctx, "music", "stop", ""); err != nil || m.Keeper.Running("music") || c.Title != "The music is stopped" {
		t.Fatal(c, err)
	}
	// with nothing left to play it is stopped after its idle time
	tone(t, filepath.Join(dir, "short.wav"), 1)
	if _, err := m.Do(ctx, "music", "play", "short"); err != nil {
		t.Fatal(err)
	}
	now("Nothing is playing | ")
	m.keeper().Tidy(ctx, time.Now().Add(time.Hour))
	if m.Keeper.Running("music") {
		t.Fatal("left running with nothing to do")
	}
}

func contextFor(d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), d)
}

func TestSwitchedOff(t *testing.T) {
	l, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	m := &Manager{Programs: l, Off: func(id string) bool { return id == "tailscale" }}
	if _, err := m.Do(context.Background(), "tailscale", "status", ""); err != errOff {
		t.Error("a part that is off does nothing", err)
	}
	if err := m.Wake(context.Background(), "tailscale"); err != errOff {
		t.Error("and is not started", err)
	}
}

func TestSaysWhatItTouches(t *testing.T) {
	const d = `{"id":"x","name":"X","talk":"command","exe":"x",%s"abilities":[{"id":"go","says":"go","label":"Go","level":"runs","steps":[{"args":["go"]}]}]}`
	for said, ok := range map[string]bool{
		`"touches":{"run":["x"]},`:               true,
		``:                                       false,
		`"touches":{},`:                          false,
		`"touches":{"run":["x"],"net":["any"]},`: false,
		`"touches":{"run":["x"],"leaves":["all"]},`: false,
	} {
		if _, err := parse([]byte(fmt.Sprintf(d, said))); (err == nil) != ok {
			t.Error(said, err)
		}
	}
}

func TestItStartsOnlyTheProgramItNames(t *testing.T) {
	const d = `{"id":"x","name":"X","talk":"command","exe":"x","places":[%q],"touches":{"run":["x"]},"abilities":[{"id":"go","says":"go","label":"Go","level":"runs","steps":[{"args":["go"]}]}]}`
	for place, ok := range map[string]bool{`%ProgramFiles%\X\x.exe`: true, `%ProgramFiles%\X\X.EXE`: true, `%SystemRoot%\System32\cmd.exe`: false} {
		if _, err := parse([]byte(fmt.Sprintf(d, place))); (err == nil) != ok {
			t.Error(place, err)
		}
	}
}
