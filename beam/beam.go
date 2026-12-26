// Package beam hands one file to another device on the same network: a web address with a long random part that only
// the code on the screen holds, open for a few minutes. Up to MostSealed the file crosses the network locked.
package beam

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Share is one file being offered.
type Share struct {
	Name   string
	URL    string
	Until  time.Time
	Sealed bool // the file crosses the network locked

	mu     sync.Mutex
	times  int
	closed bool
	server *http.Server
	file   *os.File
	timer  *time.Timer
}

// Home is this PC's address on its own network. Nothing is sent to find it.
func Home() (net.IP, error) {
	c, err := net.Dial("udp", "192.0.2.1:9")
	if err == nil {
		defer c.Close()
		if ip := c.LocalAddr().(*net.UDPAddr).IP; ip.IsPrivate() {
			return ip, nil
		}
	}
	return nil, errors.New("This PC is not on a home or office network")
}

// Start offers the file at path on ip for as long as life. The file is opened once, so what is offered is what was chosen.
func Start(path string, ip net.IP, life time.Duration) (*Share, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("That file could not be opened")
	}
	i, err := f.Stat()
	if err != nil || !i.Mode().IsRegular() {
		f.Close()
		return nil, errors.New("Only a file can be sent. Pack a folder into one first")
	}
	l, err := net.Listen("tcp", net.JoinHostPort(ip.String(), "0"))
	if err != nil {
		f.Close()
		return nil, errors.New("The network did not let Duskgrass open a way in")
	}
	token := "/" + rand.Text()
	s := &Share{Name: filepath.Base(path), URL: "http://" + l.Addr().String() + token, Until: time.Now().Add(life), file: f, Sealed: i.Size() <= MostSealed}
	var key [32]byte
	if s.Sealed {
		rand.Read(key[:])
		s.URL += "#" + base64.RawURLEncoding.EncodeToString(key[:])
	}
	s.server = &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead || r.URL.Path != token && !(s.Sealed && strings.HasPrefix(r.URL.Path, token+"/")) {
			http.NotFound(w, r)
			return
		}
		if s.Sealed {
			if sealed(w, r, token, &key, s.Name, i.Size(), f) && r.Context().Err() == nil {
				s.fetched()
			}
			return
		}
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": s.Name}))
		w.Header().Set("Cache-Control", "no-store")
		http.ServeContent(w, r, s.Name, i.ModTime(), io.NewSectionReader(f, 0, i.Size()))
		if r.Method == http.MethodGet && r.Header.Get("Range") == "" && r.Context().Err() == nil {
			s.fetched()
		}
	})}
	go s.server.Serve(l)
	s.timer = time.AfterFunc(life, s.Stop)
	return s, nil
}

func (s *Share) fetched() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.times++
}

// Times is how often the whole file has been fetched.
func (s *Share) Times() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.times
}

// Open says if it is still offered.
func (s *Share) Open() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.closed
}

// Stop ends it at once.
func (s *Share) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	s.timer.Stop()
	s.server.Close()
	s.file.Close()
}
