package hosting

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestGuarded(t *testing.T) {
	in := "<configuration>\n <gui enabled=\"true\">\n  <address>0.0.0.0:8384</address>\n </gui>\n <options>\n  <listenAddress>default</listenAddress>\n  <relaysEnabled>true</relaysEnabled>\n  <natEnabled>true</natEnabled>\n </options>\n <defaults><device><address>dynamic</address></device></defaults>\n</configuration>"
	for _, reach := range []bool{false, true} {
		out := Guarded(Guarded(in, !reach, 9000), reach, 8384)
		for _, want := range []string{"<relaysEnabled>false<", "<natEnabled>false<", "<globalAnnounceEnabled>false<", "<address>127.0.0.1:8384<", "<address>dynamic<"} {
			if !strings.Contains(out, want) {
				t.Fatal(reach, want, out)
			}
		}
		if strings.Count(out, "<listenAddress>") != 1 || strings.Contains(out, "<listenAddress>default<") != reach || strings.Contains(out, "<localAnnounceEnabled>true<") != reach {
			t.Fatal(reach, out)
		}
	}
}

func TestDaily(t *testing.T) {
	l := Local{Dir: t.TempDir()}
	for _, n := range kept {
		os.MkdirAll(filepath.Dir(filepath.Join(l.Dir, n)), 0o700)
		os.WriteFile(filepath.Join(l.Dir, n), []byte("made up"), 0o600)
	}
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.Local)
	byHand, err := l.Backup("", now.Add(-time.Hour))
	if err != nil || l.Daily(now) != nil || len(l.Backups()) != 1 {
		t.Fatal("made one while not asked to", err)
	}
	if err := l.SetTimed(true); err != nil {
		t.Fatal(err)
	}
	for h := 0; h < 24*10; h += 6 { // ten days, looked at four times a day
		if err := l.Daily(now.Add(time.Duration(h) * time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	all := l.Backups()
	if len(all) != 8 || !slices.Contains(all, byHand) || !strings.HasPrefix(all[0], "20261210-") {
		t.Fatal(all)
	}
}

// TestRealLocal runs Syncthing itself: DUSKGRASS_SYNCTHING=<its program> go test ./hosting -run RealLocal -v
func TestRealLocal(t *testing.T) {
	program := os.Getenv("DUSKGRASS_SYNCTHING")
	if program == "" {
		t.Skip("DUSKGRASS_SYNCTHING is not set")
	}
	l := Local{Dir: t.TempDir(), Program: program, Port: 18499}
	ctx, stop := context.WithTimeout(context.Background(), 2*time.Minute)
	defer stop()
	ok := func(err error) {
		t.Helper()
		if err != nil {
			log, _ := os.ReadFile(filepath.Join(l.Dir, "log.txt"))
			t.Fatal(err, "\n", string(log))
		}
	}
	open := func(addr string) bool {
		c, err := net.DialTimeout("tcp", addr, time.Second)
		if err == nil {
			c.Close()
		}
		return err == nil
	}
	ok(l.Setup(ctx))
	ok(l.Mark(true, false))
	ok(l.Start(ctx))
	defer l.Stop()
	if len(l.Password()) != 24 || !open("127.0.0.1:18499") {
		t.Fatal("not up")
	}
	time.Sleep(2 * time.Second)
	if ip := outside(); ip != "" && (open(ip+":18499") || open(ip+":22000")) {
		t.Fatal("others can reach it before they were let in")
	}
	l.Stop()
	if l.Running() || open("127.0.0.1:18499") {
		t.Fatal("did not stop")
	}
	ok(l.Mark(true, true))
	ok(l.Start(ctx))
	time.Sleep(2 * time.Second)
	if ip := outside(); ip != "" && (!open(ip+":22000") || open(ip+":18499")) {
		t.Fatal("devices should reach syncing, and still not the page")
	}
	l.Stop()
	before, _ := os.ReadFile(filepath.Join(l.Dir, "home", "key.pem"))
	name, err := l.Backup("", time.Now())
	ok(err)
	os.WriteFile(filepath.Join(l.Dir, "home", "key.pem"), []byte("spoiled"), 0o600)
	ok(l.Restore(name, time.Now()))
	if after, _ := os.ReadFile(filepath.Join(l.Dir, "home", "key.pem")); string(after) != string(before) {
		t.Fatal("not restored")
	}
	if n := l.Backups(); len(n) != 2 || !strings.Contains(n[0]+n[1], "before-restore") {
		t.Fatal(n)
	}
	ok(l.Start(ctx))
	l.Stop()
	ok(l.Delete())
	if l.Added() || l.On() {
		t.Fatal("still there")
	}
}
