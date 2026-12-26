package nearby

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Offered is what a device wants to put here.
type Offered struct {
	From  Device
	Names []string
	Size  int64
	Text  string // a message, when that is all it is
}

// Got is what arrived from one device.
type Got struct {
	From  string
	Files []string // full paths
	Text  string
}

// Receiver takes files while it is open.
type Receiver struct {
	Port int

	self  Self
	dir   string
	allow func(context.Context, Offered) bool // the person's yes, or a yes remembered
	got   func(Got)
	heard func(Device)

	server *http.Server
	end    context.CancelFunc

	mu      sync.Mutex
	busy    bool
	no      map[string]bool // addresses the person said no to, until the receiver is closed
	session *session
}

type session struct {
	id, ip, from string
	cert         string
	files        map[string]file
	tokens       map[string]string
	last         time.Time
	running      int
}

const (
	mostFiles = 500
	mostText  = 64 << 10
	quietFor  = time.Minute // a transfer that stops this long is given up, so another can come
)

// Receive opens this PC to LocalSend on ip's network until Stop: files land in dir, after allow says yes.
func (s Self) Receive(ip net.IP, dir string, allow func(context.Context, Offered) bool, got func(Got)) (*Receiver, error) {
	r := &Receiver{self: s, dir: dir, allow: allow, got: got}
	if _, err := s.serve(ip, Port, r); err != nil {
		return nil, err
	}
	ctx, end := context.WithCancel(context.Background())
	stop := r.end
	r.end = func() { end(); stop() }
	listen(ctx, ip, func(i info, from string) {
		if i.Announce != nil && *i.Announce && i.Fingerprint != s.ID { // someone is looking: answer
			s.say(ip, r.Port, false)
			c, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			s.Probe(c, from, i.Port, r.Port)
		}
	})
	s.say(ip, r.Port, true)
	return r, nil
}

// serve opens the door on port, or on any free one when that is taken.
func (s Self) serve(ip net.IP, port int, r *Receiver) (*Receiver, error) {
	l, err := net.Listen("tcp", net.JoinHostPort(ip.String(), strconv.Itoa(port)))
	if err != nil && port != 0 {
		l, err = net.Listen("tcp", net.JoinHostPort(ip.String(), "0"))
	}
	if err != nil {
		return nil, errors.New("The network did not let Duskgrass open a way in")
	}
	r.Port = l.Addr().(*net.TCPAddr).Port
	ctx, end := context.WithCancel(context.Background())
	r.end = end
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/localsend/v2/register", r.register)
	mux.HandleFunc("GET /api/localsend/v2/info", func(w http.ResponseWriter, _ *http.Request) { reply(w, r.self.info(r.Port)) })
	if r.allow != nil {
		mux.HandleFunc("POST /api/localsend/v2/prepare-upload", r.prepare)
		mux.HandleFunc("POST /api/localsend/v2/upload", r.upload)
		mux.HandleFunc("POST /api/localsend/v2/cancel", r.cancel)
	}
	r.server = &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10,
		ErrorLog:    log.New(io.Discard, "", 0),
		BaseContext: func(net.Listener) context.Context { return ctx },
		TLSConfig:   &tls.Config{Certificates: []tls.Certificate{s.cert}, ClientAuth: tls.RequestClientCert, MinVersion: tls.VersionTLS12}}
	go r.server.ServeTLS(l, "", "")
	return r, nil
}

// Stop closes the door at once. A half-arrived file is removed.
func (r *Receiver) Stop() {
	r.end()
	r.server.Close()
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// who is the fingerprint the caller proved: the handshake shows it holds the key of the certificate it sent.
func who(q *http.Request) string {
	if q.TLS == nil || len(q.TLS.PeerCertificates) == 0 {
		return ""
	}
	return fingerprint(q.TLS.PeerCertificates[0].Raw)
}

func from(q *http.Request) string {
	h, _, _ := net.SplitHostPort(q.RemoteAddr)
	return h
}

func (r *Receiver) register(w http.ResponseWriter, q *http.Request) {
	var i info
	if json.NewDecoder(http.MaxBytesReader(w, q.Body, 64<<10)).Decode(&i) != nil {
		http.Error(w, "Invalid body", 400)
		return
	}
	if id := who(q); id != "" && r.heard != nil {
		r.heard(device(i, id, from(q), i.Port))
	}
	me := r.self.info(0)
	me.Protocol = ""
	reply(w, me)
}

// safeName keeps only the last part of a name a sender chose, and nothing Windows treats specially, so it can only ever
// make a new file in the one folder.
func safeName(n string) string {
	n = n[strings.LastIndexAny(n, `/\`)+1:]
	n = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"|?*`, r) || r >= 0x200B && r <= 0x200F || r >= 0x202A && r <= 0x202E || r >= 0x2066 && r <= 0x2069 {
			return '_'
		}
		return r
	}, n)
	n = strings.Trim(n, " .")
	ext := filepath.Ext(n)
	stem := strings.TrimSuffix(n, ext)
	for len(stem)+len(ext) > 200 {
		if len(stem) == 0 {
			ext = ""
			stem = n[:200]
			break
		}
		_, size := utf8.DecodeLastRuneInString(stem)
		stem = stem[:len(stem)-size]
	}
	first, _, _ := strings.Cut(strings.ToUpper(stem), ".")
	first = strings.TrimSpace(first)
	if stem == "" || first == "CON" || first == "PRN" || first == "AUX" || first == "NUL" ||
		len(first) >= 4 && (strings.HasPrefix(first, "COM") || strings.HasPrefix(first, "LPT")) && strings.ContainsAny(first[3:], "0123456789¹²³") {
		stem = "file " + stem
	}
	return strings.Trim(stem+ext, " .")
}

func (r *Receiver) prepare(w http.ResponseWriter, q *http.Request) {
	cert := who(q)
	if cert == "" { // without a certificate it could claim to be anyone
		http.Error(w, "Rejected", 403)
		return
	}
	var o offer
	if json.NewDecoder(http.MaxBytesReader(w, q.Body, 1<<20)).Decode(&o) != nil || len(o.Files) == 0 || len(o.Files) > mostFiles {
		http.Error(w, "Invalid body", 400)
		return
	}
	r.mu.Lock()
	if s := r.session; s != nil && s.running == 0 && time.Since(s.last) > quietFor {
		r.session = nil
	}
	if r.no[from(q)] { // a no holds, so that nobody can ask over and over
		r.mu.Unlock()
		http.Error(w, "Rejected", 403)
		return
	}
	if r.busy || r.session != nil {
		r.mu.Unlock()
		http.Error(w, "Blocked by another session", 409)
		return
	}
	r.busy = true // one question at a time
	r.mu.Unlock()
	defer func() { r.mu.Lock(); r.busy = false; r.mu.Unlock() }()

	a := Offered{From: device(o.Info, cert, from(q), o.Info.Port)}
	for id, f := range o.Files {
		if f.Size < 0 || f.Size > 1<<50 || a.Size > 1<<50 {
			http.Error(w, "Invalid body", 400)
			return
		}
		f.ID, f.FileName = id, safeName(f.FileName)
		o.Files[id] = f
		a.Names, a.Size = append(a.Names, f.FileName), a.Size+f.Size
	}
	slices.Sort(a.Names)
	message := false
	if len(o.Files) == 1 {
		for _, f := range o.Files {
			if strings.HasPrefix(f.FileType, "text/") && f.Preview != "" && len(f.Preview) <= mostText && int64(len(f.Preview)) == f.Size {
				a.Text, message = f.Preview, true
			}
		}
	}
	if !r.allow(q.Context(), a) || q.Context().Err() != nil {
		if q.Context().Err() == nil {
			r.mu.Lock()
			if r.no == nil {
				r.no = map[string]bool{}
			}
			r.no[from(q)] = true
			r.mu.Unlock()
		}
		http.Error(w, "Rejected", 403)
		return
	}
	if message { // the words came with the question, so no file follows
		r.got(Got{From: a.From.Name, Text: a.Text})
		w.WriteHeader(http.StatusNoContent)
		return
	}
	s := &session{id: rand.Text(), ip: from(q), cert: cert, from: a.From.Name, files: o.Files, tokens: map[string]string{}, last: time.Now()}
	for id := range o.Files {
		s.tokens[id] = rand.Text()
	}
	r.mu.Lock()
	r.session = s
	r.mu.Unlock()
	reply(w, taken{SessionID: s.id, Files: s.tokens})
}

// current is the running session, if the caller is its sender.
func (r *Receiver) current(q *http.Request) *session {
	s := r.session
	if s == nil || q.URL.Query().Get("sessionId") != s.id || from(q) != s.ip || who(q) != s.cert {
		return nil
	}
	return s
}

func (r *Receiver) upload(w http.ResponseWriter, q *http.Request) {
	id, token := q.URL.Query().Get("fileId"), q.URL.Query().Get("token")
	r.mu.Lock()
	s := r.current(q)
	if s == nil || s.tokens[id] == "" || subtle.ConstantTimeCompare([]byte(token), []byte(s.tokens[id])) != 1 {
		r.mu.Unlock()
		http.Error(w, "Invalid token or IP address", 403)
		return
	}
	delete(s.tokens, id) // each file once
	f := s.files[id]
	s.running++
	r.mu.Unlock()

	path, err := save(r.dir, f.FileName, f.Size, http.MaxBytesReader(w, q.Body, f.Size))

	r.mu.Lock()
	s.running--
	s.last = time.Now()
	if (len(s.tokens) == 0 && s.running == 0 || err != nil) && r.session == s {
		r.session = nil
	}
	r.mu.Unlock()
	if err != nil {
		http.Error(w, "Unknown error by receiver", 500)
		return
	}
	r.got(Got{From: s.from, Files: []string{path}}) // each as it lands, so none goes unsaid if the rest never come
}

func (r *Receiver) cancel(_ http.ResponseWriter, q *http.Request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.current(q) != nil {
		r.session = nil
	}
}

// save writes a new file and never over one that is there. The name gets its place only when every byte has come.
func save(dir, name string, size int64, body io.Reader) (string, error) {
	t, err := os.CreateTemp(dir, ".arriving-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(t.Name())
	n, err := io.Copy(t, body)
	if e := t.Close(); err == nil {
		err = e
	}
	if err != nil || n != size {
		return "", errors.New("the file did not arrive whole")
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 1; i < 1000; i++ {
		p := filepath.Join(dir, name)
		if i > 1 {
			p = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
		}
		c, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) // takes the name, so nothing else can
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		c.Close()
		return p, os.Rename(t.Name(), p)
	}
	return "", errors.New("there are too many files of that name")
}
