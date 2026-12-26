package server

import (
	"os/exec"
	"strings"
	"testing"
)

func TestRead(t *testing.T) {
	s, err := Read("Welcome!\nup 5\nfield 1\nup 1036800\nload 1.50 4\nmemory 4194304 8388608\ndisk 10485760 41943040\nrestart\nbroken nginx.service\napp running web Up 12 days (healthy)\napp exited job Exited (0) 2 days ago\napp exited sync Exited (1) 3 hours ago\napp running db Up 3 days (unhealthy)\nwhat is this\nend\n")
	if err != nil || s.Up != "12 days" || s.Load != .375 || s.Used != 4<<30 || s.Size != 40<<30 || !s.Restart || len(s.Broken) != 1 || s.Broken[0] != "nginx" || len(s.Apps) != 4 {
		t.Fatalf("%+v %v", s, err)
	}
	if a := s.Apps; !a[0].On || a[0].Bad || a[1].Bad || !a[2].Bad || !a[3].Bad {
		t.Fatalf("%+v", a)
	}
	for _, bad := range []string{"", "up 5\nend", "field 1\nup 5"} {
		if _, err := Read(bad); err == nil {
			t.Fatal(bad)
		}
	}
}

func TestArgs(t *testing.T) {
	for _, bad := range []string{"", "-oProxyCommand=x", "a b", "a;b", "@host", "a@b@c", "-l@host", "$(x)"} {
		if _, err := Args(bad); err == nil {
			t.Fatal(bad)
		}
	}
	if _, err := Args("me@host.example"); err != nil {
		t.Fatal(err)
	}
	if a, err := Args("my-server.1"); err != nil || a[len(a)-2] != "my-server.1" || a[len(a)-3] != "--" {
		t.Fatal(a, err)
	}
}

func TestWhy(t *testing.T) {
	if !strings.Contains(Why("ssh: connect to host x port 22: Connection timed out").Error(), "does not answer") || strings.Contains(Why("secret-host broke").Error(), "secret") {
		t.Fatal("why")
	}
}

// The command itself, on a Linux with a plain sh.
func TestAsk(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	c := exec.Command(sh, "-s")
	c.Stdin = strings.NewReader(Ask)
	out, _ := c.Output()
	s, err := Read(string(out))
	if err != nil || s.Total == 0 || s.Size == 0 || s.Up == "" || s.Used > s.Total || s.Disk > s.Size {
		t.Fatalf("%+v %v\n%s", s, err, out)
	}
}

func TestShellNeverTrustsByItself(t *testing.T) {
	a, err := Shell("me@host.example")
	if s := strings.Join(a, " "); err != nil || !strings.Contains(s, "StrictHostKeyChecking=yes") || strings.Contains(s, "BatchMode") || a[len(a)-1] != "me@host.example" {
		t.Error(a, err)
	}
	if _, err := Shell("-oProxyCommand=calc"); err == nil {
		t.Error("an option was taken for a name")
	}
}
