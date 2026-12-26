//go:build windows

package headless

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// A stand-in for the player's end of the pipe: it sends an event first, then answers each command.
func TestNamedPipe(t *testing.T) {
	address := PipeName("duskgrass-test-" + time.Now().Format("150405.000000"))
	name, _ := windows.UTF16PtrFromString(address)
	h, err := windows.CreateNamedPipe(name, windows.PIPE_ACCESS_DUPLEX, windows.PIPE_TYPE_BYTE, 1, 4096, 4096, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	server := os.NewFile(uintptr(h), address)
	defer server.Close()
	go func() {
		windows.ConnectNamedPipe(h, nil)
		r := bufio.NewReader(server)
		for {
			s, err := r.ReadBytes('\n')
			if err != nil {
				return
			}
			var q struct {
				ID      int   `json:"request_id"`
				Command []any `json:"command"`
			}
			json.Unmarshal(s, &q)
			if q.Command[0] == "silent" {
				continue
			}
			b, _ := json.Marshal(map[string]any{"request_id": q.ID, "error": "success", "data": "heard " + q.Command[0].(string)})
			server.Write([]byte("{\"event\":\"idle\"}\n" + string(b) + "\n"))
		}
	}()
	ctx, end := contextFor(2 * time.Second)
	defer end()
	l, err := connect(ctx, DialPipe, address)
	if err != nil {
		t.Fatal(err)
	}
	defer l.c.Close()
	v, err := l.send([]any{"hello"})
	if err != nil || v != "heard hello" {
		t.Fatal(v, err)
	}
	started := time.Now()
	if _, err := l.send([]any{"silent"}); err == nil || time.Since(started) > 5*time.Second {
		t.Fatal("a silent program must not hold the caller", err, time.Since(started))
	}
}

// Ending a job ends what the started program started itself.
func TestTogether(t *testing.T) {
	c := exec.Command("cmd", "/c", "ping -n 30 127.0.0.1 >nul")
	NoWindow(c)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	end := Together(c)
	time.Sleep(time.Second)
	running := func() bool {
		out, _ := exec.Command("tasklist").Output()
		return strings.Contains(strings.ToLower(string(out)), "ping.exe")
	}
	if !running() {
		t.Skip("the child is not listed here")
	}
	end()
	done := make(chan struct{})
	go func() { c.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the program is still running")
	}
	time.Sleep(500 * time.Millisecond)
	if running() {
		t.Fatal("what it started is still running")
	}
}

// The real player over a real named pipe, when MPV names it.
func TestPlayerOnWindows(t *testing.T) {
	if os.Getenv("MPV") == "" {
		t.Skip("MPV does not name the player")
	}
	m := manager(t)
	dir := t.TempDir()
	tone(t, filepath.Join(dir, "01 first.wav"), 60)
	tone(t, filepath.Join(dir, "02 second.wav"), 60)
	m.Folders["music"] = func() string { return dir }
	m.Find = func(Program) string { return os.Getenv("MPV") }
	k := m.keeper()
	k.Adopt, k.Prepare, k.Dial = Together, NoWindow, DialPipe
	k.Pipe = func(n string) string { return PipeName("duskgrass-t-" + n) }
	m.Dial = DialPipe
	p := m.program("music")
	p.Start.Args = append(p.Start.Args, "--ao=null")
	start := time.Now()
	if _, err := m.Do(ctx, "music", "play", "everything"); err != nil {
		t.Fatal(err)
	}
	t.Log("playing in", time.Since(start))
	for _, step := range []string{"", "next", "pause"} {
		if step != "" {
			if _, err := m.Do(ctx, "music", step, ""); err != nil {
				t.Fatal(step, err)
			}
		}
		time.Sleep(time.Second)
		c, err := m.Do(ctx, "music", "now", "")
		t.Log(c.Title, "|", c.Note, err)
	}
	if _, err := m.Do(ctx, "music", "stop", ""); err != nil || k.Running("music") {
		t.Fatal(err)
	}
}
