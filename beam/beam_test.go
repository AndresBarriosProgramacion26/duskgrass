package beam

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/nacl/secretbox"
)

// A file too large to lock goes as it is, so the plain way is tried with one.
func TestShare(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a photo.jpg")
	os.WriteFile(path, []byte("picture"), 0o600)
	os.Truncate(path, MostSealed+1) // nothing is written to the disk for the rest
	s, err := Start(path, net.IPv4(127, 0, 0, 1), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	get := func(u string) (int, string, string) {
		r, err := http.Get(u)
		if err != nil {
			return 0, "", ""
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, string(b), r.Header.Get("Content-Disposition")
	}
	if code, body, how := get(s.URL); code != 200 || len(body) != MostSealed+1 || !strings.HasPrefix(body, "picture") || !strings.Contains(how, "a photo.jpg") {
		t.Fatal(code, body, how)
	}
	base := s.URL[:strings.LastIndex(s.URL, "/")]
	for _, u := range []string{base + "/", base + "/a photo.jpg", s.URL + "x"} {
		if code, body, _ := get(u); code == 200 || strings.Contains(body, "picture") {
			t.Errorf("%s gave the file", u)
		}
	}
	for i := 0; s.Times() != 1 && i < 100; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if s.Times() != 1 {
		t.Error("fetched", s.Times())
	}
	s.Stop()
	if code, _, _ := get(s.URL); code != 0 || s.Open() {
		t.Error("still open after stop")
	}
	if _, err := Start(t.TempDir(), net.IPv4(127, 0, 0, 1), time.Minute); err == nil {
		t.Error("a folder was offered")
	}
}

// Up to MostSealed nothing readable crosses the network, and what arrives opens with the key from the address only.
func TestSealed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secret plan.txt")
	want := bytes.Repeat([]byte("the words of the plan. "), 40000) // more than three pieces
	os.WriteFile(path, want, 0o600)
	s, err := Start(path, net.IPv4(127, 0, 0, 1), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	address, code, ok := strings.Cut(s.URL, "#")
	key, err := base64.RawURLEncoding.DecodeString(code)
	if !s.Sealed || !ok || err != nil || len(key) != 32 {
		t.Fatal(s.URL)
	}
	var all []byte
	for _, u := range []string{address, address + "/open.js", address + "/nacl.js", address + "/data"} {
		r, err := http.Get(u)
		if err != nil || r.StatusCode != 200 {
			t.Fatal(u, err)
		}
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if bytes.Contains(b, []byte("the words of the plan")) || bytes.Contains(b, []byte("secret plan")) || bytes.Contains(b, []byte(code)) {
			t.Error(u + " gave something readable")
		}
		all = b
	}
	var nonce [24]byte
	copy(nonce[:], all[:16])
	all = all[16:]
	var got []byte
	last := false
	for n := uint32(0); len(all) > 0; n++ {
		size := binary.BigEndian.Uint32(all)
		binary.BigEndian.PutUint32(nonce[16:], n)
		open, ok := secretbox.Open(nil, all[4:4+size], &nonce, (*[32]byte)(key))
		if !ok {
			nonce[23], last = 1, true
			open, ok = secretbox.Open(nil, all[4:4+size], &nonce, (*[32]byte)(key))
		}
		if !ok {
			t.Fatal("piece", n, "does not open")
		}
		if n > 0 {
			got = append(got, open...)
		}
		all = all[4+size:]
	}
	if !last || !bytes.Equal(got, want) {
		t.Error("not the whole file:", len(got))
	}
}
