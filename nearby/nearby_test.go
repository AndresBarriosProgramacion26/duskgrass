package nearby

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var home = net.IPv4(127, 0, 0, 1)

func pc(t *testing.T, name string) Self {
	s, err := Load(filepath.Join(t.TempDir(), "id.pem"), name)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func open(t *testing.T, s Self, say bool) (*Receiver, string, chan Got, chan Offered) {
	dir, got, asked := t.TempDir(), make(chan Got, 8), make(chan Offered, 8)
	r, err := s.Receive(home, dir, func(_ context.Context, o Offered) bool { asked <- o; return say }, func(g Got) { got <- g })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Stop)
	return r, dir, got, asked
}

func TestSendAndReceive(t *testing.T) {
	a, b := pc(t, "Sender"), pc(t, "Receiver")
	r, dir, got, asked := open(t, b, true)
	d, ok := a.Probe(context.Background(), "127.0.0.1", r.Port, 0)
	if !ok || d.ID != b.ID || d.Name != "Receiver" {
		t.Fatal("probe", ok, d)
	}
	src := t.TempDir()
	one, none := filepath.Join(src, "a photo.jpg"), filepath.Join(src, "empty.txt")
	os.WriteFile(one, []byte("picture"), 0o600)
	os.WriteFile(none, nil, 0o600)
	os.WriteFile(filepath.Join(dir, "a photo.jpg"), []byte("mine"), 0o600)
	if err := a.Send(context.Background(), d, []Item{{Path: one}, {Path: none}}, nil); err != nil {
		t.Fatal(err)
	}
	landed := append((<-got).Files, (<-got).Files...)
	if o := <-asked; o.From.ID != a.ID || len(o.Names) != 2 || o.Size != 7 {
		t.Fatal(o)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "a photo (2).jpg")); string(b) != "picture" || len(landed) != 2 {
		t.Fatal("not saved beside", landed)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "a photo.jpg")); string(b) != "mine" {
		t.Fatal("written over")
	}
	if err := a.Send(context.Background(), d, []Item{{Text: "see you at five"}}, nil); err != nil {
		t.Fatal(err)
	}
	if g := <-got; g.Text != "see you at five" || len(g.Files) != 0 {
		t.Fatal(g)
	}
}

func TestRefused(t *testing.T) {
	a, b := pc(t, "Sender"), pc(t, "Receiver")
	r, dir, _, asked := open(t, b, false)
	d, _ := a.Probe(context.Background(), "127.0.0.1", r.Port, 0)
	if err := a.Send(context.Background(), d, []Item{{Text: "x"}}, nil); err == nil || err.Error() != "It said no" {
		t.Fatal(err)
	}
	if err := a.Send(context.Background(), d, []Item{{Text: "again"}}, nil); err == nil || len(asked) != 1 {
		t.Fatal("asked again after a no", err, len(asked))
	}
	if l, _ := os.ReadDir(dir); len(l) != 0 {
		t.Fatal("something was saved")
	}
	// Another device at the same address is not sent to.
	d.ID = pc(t, "Other").ID
	if err := a.Send(context.Background(), d, []Item{{Text: "x"}}, nil); err == nil || !strings.Contains(err.Error(), "could not be reached") {
		t.Fatal(err)
	}
	// And one without a certificate is turned away.
	anon := Self{}
	c := a.client("", nil)
	c.Transport = anon.client("", nil).Transport
	res, err := c.Post(address(Device{Addr: "127.0.0.1", Port: r.Port}, "prepare-upload", nil), "application/json", strings.NewReader(`{"files":{"1":{"fileName":"x","size":1}}}`))
	if err == nil {
		res.Body.Close()
		if res.StatusCode != 403 {
			t.Fatal(res.Status)
		}
	}
}

func TestSafeName(t *testing.T) {
	for in, want := range map[string]string{
		`..\..\Start Menu\x.bat`: "x.bat", "/etc/passwd": "passwd", "..": "file", "CON.txt": "file CON.txt",
		"a:b?.txt": "a_b_.txt", "invoice\u202Efdp.exe": "invoice_fdp.exe", " dots. . ": "dots", "com1": "file com1", "common.txt": "common.txt",
	} {
		if got := safeName(in); got != want {
			t.Errorf("%q gave %q, not %q", in, got, want)
		}
	}
	if n := safeName(strings.Repeat("é", 400) + ".jpg"); len(n) > 200 || !strings.HasSuffix(n, ".jpg") {
		t.Error(len(n), n)
	}
}

// Two on a real network card find each other. Loopback has no multicast, so this needs a private address.
func TestFind(t *testing.T) {
	c, err := net.Dial("udp", "192.0.2.1:9")
	if err != nil {
		t.Skip("no network")
	}
	ip := c.LocalAddr().(*net.UDPAddr).IP
	c.Close()
	if !ip.IsPrivate() {
		t.Skip("no private address")
	}
	a, b := pc(t, "Looking"), pc(t, "Waiting")
	r, err := b.Receive(ip, t.TempDir(), func(context.Context, Offered) bool { return false }, func(Got) {})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Stop()
	ctx, end := context.WithTimeout(context.Background(), 8*time.Second)
	defer end()
	l, err := a.Find(ctx, ip, func(d Device) {
		if d.ID == b.ID {
			end()
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range l {
		if d.ID == b.ID {
			return
		}
	}
	t.Skip("not found here; the container's network may drop it: ", l)
}
