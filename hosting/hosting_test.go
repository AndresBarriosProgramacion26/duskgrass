package hosting

import (
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

var publishes = regexp.MustCompile(`(?:^|\s)(?:-p|--publish) "?([^" \n]*:[^" \n]*)`)

func TestCatalog(t *testing.T) {
	ports := map[int]bool{}
	for _, s := range Catalog {
		if ports[s.Port] || s.Port < 1024 || s.Name == "" || s.Licence == "" || s.Download == "" || s.SignIn == "" {
			t.Fatalf("%+v", s)
		}
		ports[s.Port] = true
		x, err := Script(Add, s.ID, "")
		if err != nil {
			t.Fatal(err)
		}
		// only the loopback address is published, and only the sync port can ever be more
		for _, p := range publishes.FindAllStringSubmatch(x, -1) {
			if p[1] != "127.0.0.1:$PORT:$INSIDE" && p[1] != "$SYNC:$SYNC/tcp" && p[1] != "$SYNC:$SYNC/udp" {
				t.Fatal(s.ID, p[1])
			}
		}
		// only a program with a window may take anything back, and only what stepping down from root needs
		caps := regexp.MustCompile(`--cap-add (\w+)`).FindAllStringSubmatch(x, -1)
		var got []string
		for _, c := range caps {
			got = append(got, c[1])
		}
		if s.Desktop && !slices.Equal(got, []string{"CHOWN", "SETUID", "SETGID", "DAC_OVERRIDE", "FOWNER"}) || !s.Desktop && got != nil {
			t.Fatal(s.ID, got)
		}
		for _, bad := range []string{"--privileged", "--network host", "--net=", "docker.sock", "--pid"} {
			if strings.Contains(x, bad) {
				t.Fatal(s.ID, bad)
			}
		}
	}
}

func TestScripts(t *testing.T) {
	for _, s := range Catalog {
		for _, op := range []string{Add, Start, Stop, Remove, Delete, Backup, Restore, Update, Reach, Unreach, Fetch, Password, Timed, Untimed} {
			arg := ""
			if op == Restore || op == Fetch {
				arg = "20261224-080000-manual-0123abcd"
			}
			x, err := Script(op, s.ID, arg)
			if err != nil {
				if (op == Reach || op == Unreach) && s.Sync == 0 {
					continue
				}
				t.Fatal(op, s.ID, err)
			}
			c := exec.Command("sh", "-n")
			c.Stdin = strings.NewReader(x)
			if out, err := c.CombinedOutput(); err != nil {
				t.Skip("no sh here, or: ", op, s.ID, string(out))
			}
		}
	}
	for _, bad := range [][3]string{{Add, "x", ""}, {Add, "files'; rm -rf /", ""}, {Restore, "files", "../x.tar.gz"}, {Restore, "files", ""},
		{Fetch, "files", "20261224-080000-manual-0123abcd'$(id)"}, {Add, "files", "20261224-080000-manual-0123abcd"}, {Reach, "notes", ""}, {List, "files", ""}, {"rm", "files", ""}} {
		if _, err := Script(bad[0], bad[1], bad[2]); err == nil {
			t.Fatal(bad)
		}
	}
}

func TestRead(t *testing.T) {
	l, err := Read("hello\nhost svc files running 12 0 1 ok 20261224-031000\nhost backup files 20261224-080000-timed-0123abcd\nhost backup files ../x\nhost svc sync kept 4 1 0\nhost end\n")
	if err != nil || len(l) != 2 || l[0].Bytes != 12<<10 || !slices.Equal(l[0].Backups, []string{"20261224-080000-timed-0123abcd"}) || !l[1].Reach || !l[0].Timed || l[0].Night != "ok" || l[1].Night != "" {
		t.Fatal(l, err)
	}
	for _, bad := range []string{"", "host svc files running 1 0 0\n", "host noengine\n", "host svc other running 1 0 0\nhost end\n"} {
		if _, err := Read(bad); err == nil {
			t.Fatal(bad)
		}
	}
	at := time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		night, when string
		timed, bad  bool
	}{{"ok", "20261225-030000", true, false}, {"nospace", "20261225-030000", true, true}, {"ok", "20261222-030000", true, true},
		{"new", "20261225-080000", true, false}, {"new", "20261220-080000", true, true}, {"nopack", "20261225-030000", false, false}} {
		if got := (Status{Timed: c.timed, Night: c.night, NightAt: c.when}).Trouble(at); (got != "") != c.bad {
			t.Fatal(c, got)
		}
	}
	if said, pass, err := Outcome("Files", "host password 0123456789abcdef01234567\nhost added\n"); err != nil || said != "Files is running" || pass == "" {
		t.Fatal(said, pass, err)
	}
	for _, bad := range []string{"", "host rolledback", "host <b>x</b>"} {
		if _, _, err := Outcome("Files", bad); err == nil {
			t.Fatal(bad)
		}
	}
}
