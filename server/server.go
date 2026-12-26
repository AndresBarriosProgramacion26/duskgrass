// Package server reads how the person's own server is doing, through the ssh they already use. It sends one fixed command that
// only reads, so nothing on the server changes, and it keeps nothing.
package server

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Ask is the whole command. Each line of the answer is a word and its values; what a server doesn't have is simply missing.
const Ask = `export LC_ALL=C PATH="$PATH:/usr/sbin:/sbin"
echo "field 1"
[ -r /proc/uptime ] && echo "up $(cut -d. -f1 /proc/uptime)"
[ -r /proc/loadavg ] && echo "load $(cut -d' ' -f1 /proc/loadavg) $(getconf _NPROCESSORS_ONLN 2>/dev/null || echo 1)"
[ -r /proc/meminfo ] && awk '/^MemTotal:/{t=$2}/^MemAvailable:/{a=$2}END{print "memory",t-a,t}' /proc/meminfo
df -Pk / 2>/dev/null | awk 'NR==2{print "disk",$3,$3+$4}'
[ -e /var/run/reboot-required ] && echo "restart"
command -v systemctl >/dev/null 2>&1 && systemctl --failed --no-legend --plain 2>/dev/null | awk '{print "broken",$1}' | head -n 8
command -v docker >/dev/null 2>&1 && timeout 5 docker ps -a --format 'app {{.State}} {{.Names}} {{.Status}}' 2>/dev/null | head -n 60
echo "end"`

// App is one container.
type App struct {
	Name string `json:"name"`
	Note string `json:"note"`
	On   bool   `json:"on"`
	Bad  bool   `json:"bad"`
}

type State struct {
	Up      string   `json:"up"`
	Load    float64  `json:"load"` // share of all processors, 1 is all of them
	Used    int64    `json:"used"` // bytes
	Total   int64    `json:"total"`
	Disk    int64    `json:"disk"`
	Size    int64    `json:"size"`
	Restart bool     `json:"restart"`
	Broken  []string `json:"broken"`
	Apps    []App    `json:"apps"`
}

var errOdd = errors.New("The server answered with something Duskgrass doesn't understand")

// Read takes the answer apart. Text from the server is only ever shown.
func Read(out string) (*State, error) {
	s, begun, over := &State{Broken: []string{}, Apps: []App{}}, false, false
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) == 0 {
			continue
		}
		if !begun { // a greeting may come first
			begun = strings.TrimSpace(l) == "field 1"
			continue
		}
		n := func(i int) int64 {
			if i >= len(f) {
				return 0
			}
			v, _ := strconv.ParseInt(f[i], 10, 64)
			return max(v, 0)
		}
		switch f[0] {
		case "up":
			s.Up = since(time.Duration(n(1)) * time.Second)
		case "load":
			if len(f) > 2 {
				v, _ := strconv.ParseFloat(f[1], 64)
				s.Load = v / float64(max(n(2), 1))
			}
		case "memory":
			s.Used, s.Total = n(1)<<10, n(2)<<10
		case "disk":
			s.Disk, s.Size = n(1)<<10, n(2)<<10
		case "restart":
			s.Restart = true
		case "broken":
			if len(f) > 1 {
				s.Broken = append(s.Broken, strings.TrimSuffix(f[1], ".service"))
			}
		case "app":
			if len(f) > 2 {
				note := strings.Join(f[3:], " ")
				a := App{Name: f[2], Note: note, On: f[1] == "running"}
				a.Bad = f[1] == "restarting" || f[1] == "dead" || strings.Contains(note, "(unhealthy)") || f[1] == "exited" && !strings.HasPrefix(note, "Exited (0)")
				s.Apps = append(s.Apps, a)
			}
		case "end":
			over = true
		}
	}
	if !begun || !over {
		return nil, errOdd
	}
	return s, nil
}

func since(d time.Duration) string {
	n, what := int(d.Hours())/24, "day"
	if n == 0 {
		n, what = int(d.Hours()), "hour"
	}
	if n == 0 {
		n, what = int(d.Minutes()), "minute"
	}
	if n != 1 {
		what += "s"
	}
	return fmt.Sprintf("%d %s", n, what)
}

var host = regexp.MustCompile(`^(?:[a-z_][a-z0-9_-]{0,31}@)?[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)

// Args are ssh's own. It never asks anything, never trusts a new server by itself and forwards nothing.
func Args(name string) ([]string, error) {
	if !host.MatchString(name) { // a name, or an account and a name; never an option
		return nil, errors.New("The server's name in server.json can't be used")
	}
	return []string{"-T", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes", "-o", "ConnectTimeout=8", "-o", "ClearAllForwardings=yes", "-o", "ForwardAgent=no", "-o", "ControlMaster=no", "--", name, "sh -s"}, nil
}

// Shell are ssh's own for a terminal the person types into: it may ask them for a passphrase, but never trusts a new
// server by itself and forwards nothing.
func Shell(name string) ([]string, error) {
	if !host.MatchString(name) {
		return nil, errors.New("The server's name in server.json can't be used")
	}
	return []string{"-t", "-o", "StrictHostKeyChecking=yes", "-o", "ConnectTimeout=8", "-o", "ClearAllForwardings=yes", "-o", "ForwardAgent=no", "-o", "ControlMaster=no", "--", name}, nil
}

// Why says a failed connection in plain words.
func Why(said string) error {
	low := strings.ToLower(said)
	for _, w := range [][2]string{
		{"host key verification failed", "The server is not the one this PC knows, or it was never connected from here. Nothing was sent"},
		{"identification has changed", "The server is not the one this PC knows. Nothing was sent"},
		{"permission denied", "The server did not accept this PC's key"},
		{"could not resolve", "The server can't be found. Is this PC online?"},
		{"timed out", "The server does not answer"},
		{"refused", "The server is there, but takes no connection"},
		{"no route", "The server can't be reached from this network"},
		{"unreachable", "The server can't be reached from this network"},
	} {
		if strings.Contains(low, w[0]) {
			return errors.New(w[1])
		}
	}
	return errors.New("The server could not be read")
}
