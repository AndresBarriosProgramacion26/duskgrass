//go:build linux || darwin

package browse

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestAnAIUsesTheBrowserScreen(t *testing.T) {
	e, dir := start(t), t.TempDir()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, shop)
	}))
	defer srv.Close()
	address := "http://shop.example" + srv.URL[strings.LastIndexByte(srv.URL, ':'):] + "/"

	b := NewBrowser(e, OpenHistory(filepath.Join(dir, "history.json")), filepath.Join(dir, "tabs.json"))
	b.Start()
	var one sync.Mutex // stands for the browser's one goroutine
	a := &Agent{On: func(f func(*Browser)) { one.Lock(); defer one.Unlock(); f(b) }}
	file := filepath.Join(dir, "screen.json")
	end, err := a.Serve(file)
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithTimeout(context.Background(), 60*time.Second)
	defer stop()
	send := func(q Request) Reply {
		t.Helper()
		r, err := Send(ctx, file, q)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	yes := func(r Reply) Reply {
		t.Helper()
		if r.Error != "" || r.Ticket == "" {
			t.Fatal("not planned:", r.Error)
		}
		return send(Request{Ticket: r.Ticket})
	}

	if r := send(Request{Tool: "read", Caller: "Claude"}); r.Error != errNoPage.Error() {
		t.Error("read with no page:", r)
	}
	for _, bad := range []string{"file:///etc/passwd", "http://127.0.0.1:80/", "javascript:alert(1)"} {
		if r := send(Request{Tool: "open", Arg: bad, Caller: "Claude"}); r.Ticket != "" && !strings.HasPrefix(Address(bad), Search) {
			t.Error("an AI may open", bad)
		}
	}
	r := send(Request{Tool: "open", Arg: address, Caller: "Claude"})
	if r.Ask == nil {
		t.Fatal("a made-up address went unasked")
	}
	if r = yes(r); r.Said != "Opened" {
		t.Fatal(r.Error)
	}
	r = send(Request{Tool: "read", Caller: "Claude"})
	if r.Ask == nil {
		t.Fatal("an AI away from this PC read a site unasked")
	}
	if r = yes(r); !strings.Contains(r.Said, "Grass seed") || strings.Contains(r.Said, "hunter2") {
		t.Fatal("read:", r.Said, r.Error)
	}
	if again := send(Request{Tool: "read", Caller: "Claude"}); again.Ask != nil {
		t.Error("asked twice for one site")
	}
	ref := func(name string) string {
		for _, line := range strings.Split(r.Said, "\n") {
			if f := strings.Fields(line); strings.Contains(line, `"`+name+`"`) {
				return f[0]
			}
		}
		t.Fatal("no control", name)
		return ""
	}
	press := send(Request{Tool: "press", Arg: ref("Buy now"), Caller: "Claude"})
	if press.Ask == nil || !strings.Contains(press.Ask.Title, "Buy now") {
		t.Fatal("a button was pressed unasked:", press)
	}
	if done := yes(press); done.Error != "" {
		t.Error(done.Error)
	}
	if again := send(Request{Ticket: press.Ticket}); again.Error == "" {
		t.Error("one yes counted twice")
	}
	if typed := send(Request{Tool: "type", Arg: ref("Note for the seller") + " by the door", Caller: "Claude"}); typed.Ask == nil || typed.Ask.Lines[0] != "by the door" {
		t.Error("typing:", typed)
	}
	if typed := send(Request{Tool: "type", Arg: ref("Password") + " x", Caller: "Claude"}); typed.Error != errSecret.Error() {
		t.Error("typed a password:", typed)
	}

	// a page the person asks for again is brought forward, not opened twice
	before := len(b.tabs)
	yes(send(Request{Tool: "open", Arg: "http://other.example/", Caller: "Claude"}))
	yes(send(Request{Tool: "visit", Arg: address}))
	one.Lock()
	if len(b.tabs) != before+1 || b.At() != address {
		t.Error("tabs:", len(b.tabs), "from", before, "in front", b.At())
	}
	one.Unlock()

	// without the key nothing is said, and a web page could not ask either
	var at Where
	load(file, &at)
	for _, h := range []map[string]string{{}, {"Authorization": "Bearer wrong"}, {"Authorization": "Bearer " + at.Key, "Origin": "http://evil.example"}} {
		req, _ := http.NewRequest(http.MethodPost, at.URL, strings.NewReader(`{"tool":"read"}`))
		for k, v := range h {
			req.Header.Set(k, v)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil || res.StatusCode != http.StatusForbidden {
			t.Error("answered", h, err)
		}
	}

	end()
	if _, err := os.Stat(file); err == nil {
		t.Error("the file stays after the screen is gone")
	}
	if _, err := Send(ctx, file, Request{Tool: "read"}); err != ErrNoScreen {
		t.Error(err)
	}
}
