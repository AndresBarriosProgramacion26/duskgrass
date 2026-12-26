package nearby

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// found collects who answered, once each.
type found struct {
	mu   sync.Mutex
	list map[string]Device
	tell func(Device)
}

func (f *found) add(self Self, d Device) {
	if d.ID == "" || d.ID == self.ID || d.Port <= 0 || d.Port > 65535 {
		return
	}
	f.mu.Lock()
	_, had := f.list[d.ID]
	f.list[d.ID] = d
	f.mu.Unlock()
	if !had && f.tell != nil {
		f.tell(d)
	}
}

func (f *found) all() []Device {
	f.mu.Lock()
	defer f.mu.Unlock()
	l := []Device{}
	for _, d := range f.list {
		l = append(l, d)
	}
	slices.SortFunc(l, func(a, b Device) int { return strings.Compare(a.Name+a.ID, b.Name+b.ID) })
	return l
}

// Probe asks the device at addr who it is. What it proves with its certificate is its ID.
func (s Self) Probe(ctx context.Context, addr string, port, myPort int) (Device, bool) {
	var id string
	c := s.client("", &id)
	b, err := json.Marshal(s.info(myPort))
	if err != nil {
		return Device{}, false
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, address(Device{Addr: addr, Port: port}, "register", nil), bytes.NewReader(b))
	if err != nil {
		return Device{}, false
	}
	r.Header.Set("Content-Type", "application/json")
	res, err := c.Do(r)
	if err != nil {
		return Device{}, false
	}
	defer res.Body.Close()
	var i info
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&i) != nil || id == s.ID {
		return Device{}, false
	}
	return device(i, id, addr, port), true
}

// netOf is the network card that holds ip.
func netOf(ip net.IP) *net.Interface {
	l, _ := net.Interfaces()
	for _, i := range l {
		a, _ := i.Addrs()
		for _, x := range a {
			if n, ok := x.(*net.IPNet); ok && n.IP.Equal(ip) {
				return &i
			}
		}
	}
	return nil
}

// others is every other address beside ip in its block of 256, for a network that drops announcements.
func others(ip net.IP) (l []string) {
	v := ip.To4()
	if v == nil || !v.IsPrivate() {
		return nil
	}
	for n := 1; n < 255; n++ {
		if byte(n) != v[3] {
			l = append(l, net.IPv4(v[0], v[1], v[2], byte(n)).String())
		}
	}
	return l
}

// listen hears announcements on ip's network until ctx ends.
func listen(ctx context.Context, ip net.IP, heard func(info, string)) (bool, error) {
	i := netOf(ip)
	if i == nil || i.Flags&net.FlagMulticast == 0 {
		return false, nil
	}
	c, err := net.ListenMulticastUDP("udp4", i, &net.UDPAddr{IP: group, Port: Port})
	if err != nil {
		return false, err
	}
	context.AfterFunc(ctx, func() { c.Close() })
	go func() {
		b := make([]byte, 8<<10)
		for {
			n, from, err := c.ReadFromUDP(b)
			if err != nil {
				return
			}
			var m info
			if json.Unmarshal(b[:n], &m) == nil && m.Protocol == "https" {
				heard(m, from.IP.String())
			}
		}
	}()
	return true, nil
}

// say puts this PC on ip's network once: with ask, so that the others answer.
func (s Self) say(ip net.IP, port int, ask bool) {
	c, err := net.DialUDP("udp4", &net.UDPAddr{IP: ip}, &net.UDPAddr{IP: group, Port: Port})
	if err != nil {
		return
	}
	defer c.Close()
	i := s.info(port)
	i.Announce = &ask
	if b, err := json.Marshal(i); err == nil {
		c.Write(b)
	}
}

// Find looks for devices with LocalSend open on ip's network, telling each as it answers. It first announces, and
// where nothing answers it asks the 253 neighbouring addresses one by one.
func (s Self) Find(ctx context.Context, ip net.IP, tell func(Device)) ([]Device, error) {
	ctx, end := context.WithTimeout(ctx, 9*time.Second)
	defer end()
	f := &found{list: map[string]Device{}, tell: tell}
	// Those who hear the announcement answer to a door of our own, open only while looking.
	r, err := s.serve(ip, 0, &Receiver{self: s, heard: func(d Device) { f.add(s, d) }})
	if err != nil {
		return nil, err
	}
	defer r.Stop()
	if _, err := listen(ctx, ip, func(i info, from string) { // the other way they may answer
		if d, ok := s.Probe(ctx, from, i.Port, r.Port); ok {
			f.add(s, d)
		}
	}); err != nil {
		// Another program holds the port; the answers to our own door and the sweep still work.
		_ = err
	}
	for _, wait := range []time.Duration{100 * time.Millisecond, 500 * time.Millisecond, 1500 * time.Millisecond} {
		select {
		case <-ctx.Done():
			return f.all(), nil
		case <-time.After(wait):
		}
		s.say(ip, r.Port, true)
	}
	if len(f.all()) == 0 {
		var wg sync.WaitGroup
		slots := make(chan struct{}, 48)
		for _, a := range others(ip) {
			slots <- struct{}{}
			wg.Go(func() {
				defer func() { <-slots }()
				c, cancel := context.WithTimeout(ctx, 1200*time.Millisecond)
				defer cancel()
				if d, ok := s.Probe(c, a, Port, r.Port); ok {
					f.add(s, d)
				}
			})
		}
		wg.Wait()
	}
	return f.all(), nil
}
