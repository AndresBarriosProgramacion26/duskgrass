package netcheck

import (
	"context"
	"net"
	"strings"
	"testing"
)

func pings(ms, n int) (l []int) {
	for range n {
		l = append(l, ms)
	}
	return l
}

func first(r Reading) string { p := Explain(r); return p.Slow[0].Name }

func TestSaysWhereTheSlowPartIs(t *testing.T) {
	fine := Reading{Connected: true, OnWifi: true, Router: pings(3, 20), Internet: pings(24, 20)}
	for want, change := range map[string]func(*Reading){
		"quick":            func(*Reading) {},
		"to your router":   func(r *Reading) { r.Router = append(pings(60, 10), pings(-1, 10)...) },
		"past your router": func(r *Reading) { r.Internet = pings(300, 20) },
		"No internet":      func(r *Reading) { r.Internet = pings(-1, 20) },
		"Nothing answers":  func(r *Reading) { r.Internet, r.Router = pings(-1, 20), pings(-1, 20) },
		"Not connected":    func(r *Reading) { r.Connected = false },
	} {
		r := fine
		change(&r)
		if got := first(r); !strings.Contains(got, want) {
			t.Error(want, "got", got)
		}
	}
	// a router that ignores pings is not the fault
	r := fine
	r.Router = pings(-1, 20)
	if !strings.Contains(first(r), "quick") {
		t.Error(first(r))
	}
}

// The fault found on the owner's PC: a healthy link that had dropped 8 times in a week.
func TestExplainsDrops(t *testing.T) {
	r, err := Read(`{"connected":true,"wifi":true,"router":[3,3],"internet":[24,90],"drops":8,"public":true,"firewall":"True","using":[{"name":"zen","count":4}],"near":[{"address":"192.168.1.1","name":"","router":true}]}`)
	if err != nil {
		t.Fatal(err)
	}
	r.Wireless = &Wifi{Signal: 83, Auth: 9}
	p := Explain(r)
	text := ""
	for _, l := range append(p.Slow, p.Safe...) {
		text += l.Name + " " + l.Note + "\n"
	}
	if !strings.Contains(text, "disconnected 8 times") || !strings.Contains(text, "Newest kind") || !p.Restart || len(p.Near) != 1 {
		t.Fatal(text, p)
	}
	r.Wireless = &Wifi{Signal: 83, Auth: 1}
	if Explain(r).Safe[0].Name != "Open Wi-Fi" {
		t.Error("an open network was not said")
	}
}

func TestReach(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	got, err := Reach(context.Background(), "127.0.0.1", []struct{ Port, What string }{{port, "Test"}})
	if err != nil || len(got) != 2 || got[0].Bad {
		t.Fatal(err, got)
	}
	l.Close()
	if got, _ = Reach(context.Background(), "127.0.0.1", []struct{ Port, What string }{{port, "Test"}}); len(got) != 1 || got[0].Bad || !strings.Contains(got[0].Note, "is there") {
		t.Fatal("a refusal means it is there", got)
	}
	for _, bad := range []string{"", "a b", "-x", "http://x/y"} {
		if _, err := Reach(context.Background(), bad, Ports); err == nil {
			t.Error("took", bad)
		}
	}
}
