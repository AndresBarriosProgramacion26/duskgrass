// Package fetch downloads a file the person asked for. A stopped or broken download stays as <name>.crdownload in the
// same folder, the way the browser screen shows one that is not finished, and asking for the same address again
// carries on where it stopped. Nothing runs when nothing is downloading.
package fetch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"field/arch"
)

const part = ".crdownload"

var (
	ErrAddress = errors.New("That is not a web address")
	ErrBusy    = errors.New("That is already downloading")
	ErrPage    = errors.New("That address is a web page, not a file")
	ErrRoom    = errors.New("There is not enough room for it")
	errChanged = errors.New("It changed on the server, so it starts again")
)

// Partial is a download that is not finished.
type Partial struct {
	URL   string `json:"url"`
	Name  string `json:"name"`  // what it will be called
	File  string `json:"file"`  // where it is until then
	Check string `json:"check"` // the server's mark of this version of the file
	Size  int64  `json:"size"`  // 0 when the server did not say
}

// Manager keeps the list of unfinished downloads in one file, which holds their addresses and stays on this PC.
type Manager struct {
	Dir    string // where downloads land
	State  string // the file with the unfinished ones
	Room   func(dir string) int64
	Client *http.Client
	Wait   time.Duration // between tries

	mu     sync.Mutex
	active map[string]bool
}

// Address checks what was given and returns it ready to use. Only http and https, and no name or password in it.
func Address(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 4000 || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" || u.User != nil {
		return "", ErrAddress
	}
	return u.String(), nil
}

func (m *Manager) client() *http.Client {
	if m.Client != nil {
		return m.Client
	}
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.ResponseHeaderTimeout = 30 * time.Second
	t.DisableCompression = true // the bytes on disk must be the server's, or carrying on would not fit
	return &http.Client{Transport: t, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 8 || r.URL.Scheme != "https" && r.URL.Scheme != "http" || via[0].URL.Scheme == "https" && r.URL.Scheme != "https" {
			return errors.New("The address leads somewhere it should not")
		}
		return nil
	}}
}

func (m *Manager) read() []Partial { // locked
	var l []Partial
	if b, err := os.ReadFile(m.State); err == nil {
		json.Unmarshal(b, &l)
	}
	return l
}

// keep puts p in the list, or takes the address out of it when p is nil.
func (m *Manager) keep(address string, p *Partial) {
	m.mu.Lock()
	defer m.mu.Unlock()
	l := slices.DeleteFunc(m.read(), func(x Partial) bool {
		_, err := os.Stat(x.File)
		return x.URL == address || err != nil
	})
	if p != nil {
		l = append(l, *p)
	}
	b, _ := json.Marshal(l)
	if os.WriteFile(m.State+".new", b, 0o600) == nil {
		os.Rename(m.State+".new", m.State)
	}
}

// Unfinished finds a stopped download by its address or by the name of its file.
func (m *Manager) Unfinished(addressOrName string) (Partial, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range m.read() {
		if p.URL == addressOrName || filepath.Base(p.File) == addressOrName {
			if _, err := os.Stat(p.File); err == nil {
				return p, true
			}
		}
	}
	return Partial{}, false
}

// Get downloads the address and returns the finished file, marked as one from the internet. It tries again by itself after a broken connection.
func (m *Manager) Get(ctx context.Context, address string, progress func(done, total int64)) (string, error) {
	address, err := Address(address)
	if err != nil {
		return "", err
	}
	m.mu.Lock()
	if m.active[address] {
		m.mu.Unlock()
		return "", ErrBusy
	}
	if m.active == nil {
		m.active = map[string]bool{}
	}
	m.active[address] = true
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.active, address)
		m.mu.Unlock()
	}()

	wait := m.Wait
	if wait == 0 {
		wait = 2 * time.Second
	}
	last := int64(-1)
	for tries := 0; ; {
		to, done, again, err := m.try(ctx, address, progress)
		if err == nil || !again || ctx.Err() != nil {
			return to, err
		}
		if done > last { // it got further, so the count of tries starts again
			last, tries = done, 0
		}
		if tries++; tries > 4 {
			return "", err
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(time.Duration(tries) * wait):
		}
	}
}

// try is one connection. again says that another one could get further.
func (m *Manager) try(ctx context.Context, address string, progress func(int64, int64)) (to string, done int64, again bool, err error) {
	p, resume := m.Unfinished(address)
	var have int64
	if resume {
		i, err := os.Stat(p.File)
		if err != nil {
			return "", 0, true, err
		}
		have = i.Size()
	}
	r, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return "", 0, false, ErrAddress
	}
	r.Header.Set("User-Agent", "Duskgrass")
	r.Header.Set("Accept-Encoding", "identity")
	if have > 0 && p.Check != "" { // without a mark the two halves could be of different files
		r.Header.Set("Range", fmt.Sprintf("bytes=%d-", have))
		r.Header.Set("If-Range", p.Check)
	}
	a, err := m.client().Do(r)
	if err != nil {
		return "", have, true, errors.New("The server could not be reached")
	}
	defer a.Body.Close()

	total := int64(0)
	switch {
	case a.StatusCode == http.StatusOK:
		have, total = 0, max(a.ContentLength, 0)
	case a.StatusCode == http.StatusPartialContent && have > 0:
		var from, end, all int64
		if _, err := fmt.Sscanf(a.Header.Get("Content-Range"), "bytes %d-%d/%d", &from, &end, &all); err != nil || from != have || end != all-1 {
			os.Remove(p.File)
			return "", 0, true, errChanged
		}
		total = all
	case a.StatusCode == http.StatusRequestedRangeNotSatisfiable && have > 0:
		os.Remove(p.File)
		return "", 0, true, errChanged
	case a.StatusCode == http.StatusNotFound || a.StatusCode == http.StatusGone:
		return "", have, false, errors.New("It is not at that address")
	case a.StatusCode == http.StatusUnauthorized || a.StatusCode == http.StatusForbidden:
		return "", have, false, errors.New("The server wants a sign-in. Download it in the browser")
	default:
		return "", have, a.StatusCode >= 500 || a.StatusCode == 429, fmt.Errorf("The server answered %d", a.StatusCode)
	}

	// a page where a file was asked for is a sign-in or an error page, also when carrying on
	given := Name(a.Header.Get("Content-Disposition"), a.Request.URL, "") // before an ending is made up for it
	if t, _, _ := mime.ParseMediaType(a.Header.Get("Content-Type")); t == "text/html" && !strings.HasPrefix(strings.ToLower(filepath.Ext(given)), ".htm") {
		return "", have, false, ErrPage
	}
	if !resume {
		name := Name(a.Header.Get("Content-Disposition"), a.Request.URL, a.Header.Get("Content-Type"))
		p = Partial{URL: address, Name: name}
		if err := os.MkdirAll(m.Dir, 0o755); err != nil {
			return "", 0, false, errors.New("The Downloads folder could not be made")
		}
		f, err := create(m.Dir, name)
		if err != nil {
			return "", 0, false, errors.New("Windows does not let Duskgrass write into Downloads")
		}
		f.Close()
		p.File = f.Name()
	}
	p.Size, p.Check = total, mark(a.Header)
	if m.Room != nil && total-have > m.Room(m.Dir) {
		if have == 0 {
			os.Remove(p.File)
		}
		return "", have, false, ErrRoom
	}
	m.keep(address, &p)

	flags := os.O_WRONLY | os.O_APPEND
	if have == 0 {
		flags = os.O_WRONLY | os.O_TRUNC
	}
	f, err := os.OpenFile(p.File, flags, 0o644)
	if err != nil {
		return "", have, false, errors.New("Its file could not be written")
	}
	done = have
	buf := make([]byte, 256<<10)
	for err == nil {
		var n int
		n, err = a.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				return "", done, false, errors.New("Its file could not be written. The drive may be full")
			}
			done += int64(n)
			progress(done, total)
		}
		if ctx.Err() != nil && err != io.EOF { // stopped, even when more has already arrived
			err = ctx.Err()
		}
	}
	if cerr := f.Close(); cerr != nil {
		return "", done, false, errors.New("Its file could not be written")
	}
	if err != io.EOF || total > 0 && done != total {
		return "", done, true, errors.New("The download broke off. Ask for it again to carry on")
	}

	// the same mark a browser leaves, without what in the address could be a key to get in with
	u, _ := url.Parse(address)
	u.RawQuery, u.Fragment = "", ""
	Mark(p.File, "[ZoneTransfer]\r\nZoneId=3\r\nHostUrl="+u.String()+"\r\n")
	ext := filepath.Ext(p.Name)
	for i := 0; ; i++ {
		to = arch.Free(m.Dir, strings.TrimSuffix(p.Name, ext), ext)
		if err = os.Rename(p.File, to); err == nil {
			break
		}
		if i == 20 { // a virus scanner can hold it for a moment
			return "", done, false, errors.New("It is downloaded, but Windows did not let Duskgrass give it its name")
		}
		time.Sleep(150 * time.Millisecond)
	}
	m.keep(address, nil)
	return to, done, false, nil
}

// Mark writes Windows' note about where a file came from. Only NTFS drives can hold one.
var Mark = func(file, note string) {}

func mark(h http.Header) string {
	if e := h.Get("ETag"); e != "" && !strings.HasPrefix(e, "W/") {
		return e
	}
	return h.Get("Last-Modified")
}

// create reserves an unused <name>.crdownload.
func create(dir, name string) (*os.File, error) {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 1; i < 1000; i++ {
		n := name
		if i > 1 {
			n = base + " (" + strconv.Itoa(i) + ")" + ext
		}
		f, err := os.OpenFile(filepath.Join(dir, n+part), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if !errors.Is(err, os.ErrExist) {
			return f, err
		}
	}
	return nil, os.ErrExist
}

// Name is what to call the file: the server's suggestion or the end of the address, made safe for Windows.
func Name(disposition string, u *url.URL, kind string) string {
	name := ""
	if _, p, err := mime.ParseMediaType(disposition); err == nil {
		name = p["filename"]
	}
	if name == "" && u != nil {
		name = path.Base(u.Path)
	}
	name = Safe(name)
	if name == "" {
		name = "download"
	}
	if filepath.Ext(name) == "" {
		if t, _, _ := mime.ParseMediaType(kind); t != "" {
			if e := map[string]string{"application/pdf": ".pdf", "application/zip": ".zip", "image/jpeg": ".jpg", "image/png": ".png", "text/plain": ".txt", "text/html": ".html", "video/mp4": ".mp4", "audio/mpeg": ".mp3"}[t]; e != "" {
				name += e
			}
		}
	}
	return name
}

// Safe leaves only a plain file name: no folders, no characters or names Windows keeps for itself.
func Safe(name string) string {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.Map(func(r rune) rune {
		// the last group turns a name around on the screen, so that a program could look like a picture
		if r < 32 || strings.ContainsRune(`<>:"|?*`, r) || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 || r == utf8.RuneError {
			return -1
		}
		return r
	}, name)
	name = strings.Trim(name, " .")
	if r := []rune(name); len(r) > 150 {
		ext := []rune(filepath.Ext(name))
		if len(ext) > 20 {
			ext = nil
		}
		name = string(r[:150-len(ext)]) + string(ext)
	}
	stem, _, _ := strings.Cut(strings.ToUpper(name), ".")
	switch stem = strings.TrimSpace(stem); {
	case stem == "CON" || stem == "PRN" || stem == "AUX" || stem == "NUL",
		len(stem) == 4 && (strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) && stem[3] >= '0' && stem[3] <= '9':
		name = "_" + name
	}
	if strings.EqualFold(name, "desktop.ini") || strings.HasSuffix(strings.ToLower(name), part) {
		name = "_" + name
	}
	return name
}
