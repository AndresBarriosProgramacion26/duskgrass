package netcheck

import (
	"context"
	"errors"
	"net"
	"regexp"
	"strings"
	"syscall"
	"time"
)

var named = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,253}$`)

// Ports are the doors tried, by what usually answers there.
var Ports = []struct{ Port, What string }{{"443", "Web pages"}, {"80", "Web pages, unencrypted"}, {"22", "Remote command line (SSH)"}, {"445", "Shared folders"}, {"3389", "Remote desktop"}, {"9100", "Printing"}, {"631", "Printing"}}

// Reach says whether the machine with this name or address answers, and on which of the usual doors.
func Reach(ctx context.Context, to string, ports []struct{ Port, What string }) ([]Line, error) {
	to = strings.TrimSpace(to)
	if !named.MatchString(to) || strings.HasPrefix(to, "-") {
		return nil, errors.New("Type a machine's name or address, such as printer or 192.168.1.20")
	}
	ctx, stop := context.WithTimeout(ctx, 4*time.Second)
	defer stop()
	at, err := net.DefaultResolver.LookupHost(ctx, to)
	if err != nil || len(at) == 0 {
		return []Line{{to, "No address found for that name", true}}, nil
	}
	type answer struct{ open, there bool }
	got := make([]chan answer, len(ports))
	for i, p := range ports {
		got[i] = make(chan answer, 1)
		go func() {
			c, err := (&net.Dialer{Timeout: 1500 * time.Millisecond}).DialContext(ctx, "tcp", net.JoinHostPort(at[0], p.Port))
			if err == nil {
				c.Close()
			}
			got[i] <- answer{err == nil, err == nil || errors.Is(err, syscall.ECONNREFUSED) || err != nil && strings.Contains(err.Error(), "refused")}
		}()
	}
	var open []Line
	there := false
	for i, p := range ports {
		a := <-got[i]
		there = there || a.there
		if a.open {
			open = append(open, Line{p.What, "Answers on port " + p.Port, false})
		}
	}
	first := Line{to, "Reached at " + at[0], false}
	switch {
	case !there:
		first = Line{to, "No answer. It may be off, asleep, on another network, or its firewall is closed", true}
	case len(open) == 0:
		first.Note = "It is there, but none of the usual doors is open"
	}
	return append([]Line{first}, open...), nil
}
