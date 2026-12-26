package nearby

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// Item is one thing to send: a file by its path, or a piece of text.
type Item struct {
	Path string
	Text string
}

// client talks to one device and no other: the connection is refused unless it holds the certificate with that
// fingerprint, so what is sent can't be read or taken by another on the network. An empty id takes any, to learn it.
func (s Self) client(id string, got *string) *http.Client {
	return &http.Client{Transport: &http.Transport{Proxy: nil, DisableKeepAlives: id == "",
		DialContext: (&net.Dialer{Timeout: 3 * time.Second}).DialContext,
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12, // checked below instead: these certificates sign themselves
			// Always shown, whatever issuers the other side names: LocalSend writes the same name in another encoding.
			GetClientCertificate: func(*tls.CertificateRequestInfo) (*tls.Certificate, error) { return &s.cert, nil },
			VerifyConnection: func(c tls.ConnectionState) error {
				if len(c.PeerCertificates) == 0 {
					return errors.New("no certificate")
				}
				f := fingerprint(c.PeerCertificates[0].Raw)
				if id != "" && f != id {
					return errors.New("another device answered")
				}
				if got != nil {
					*got = f
				}
				return nil
			}}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func address(d Device, path string, q url.Values) string {
	u := url.URL{Scheme: "https", Host: net.JoinHostPort(d.Addr, strconv.Itoa(d.Port)), Path: "/api/localsend/v2/" + path, RawQuery: q.Encode()}
	return u.String()
}

var refusals = map[int]string{401: "It wants a PIN, which Duskgrass can't give yet. Turn the PIN off in LocalSend there",
	403: "It said no", 409: "It is busy with another transfer", 429: "It says it was asked too often. Try again in a minute"}

func refused(code int) error {
	if w := refusals[code]; w != "" {
		return errors.New(w)
	}
	return errors.New("It could not take it (" + strconv.Itoa(code) + ")")
}

// Send gives the items to d, which asks its own owner first. step, when given, hears the bytes sent and their total.
func (s Self) Send(ctx context.Context, d Device, items []Item, step func(done, total int64)) error {
	o := offer{Info: s.info(Port), Files: map[string]file{}}
	open := map[string]io.Reader{}
	var total int64
	for _, it := range items {
		id := rand.Text()
		if it.Path == "" {
			o.Files[id] = file{ID: id, FileName: id[:8] + ".txt", Size: int64(len(it.Text)), FileType: "text/plain", Preview: it.Text}
			open[id] = bytes.NewReader([]byte(it.Text))
		} else {
			f, err := os.Open(it.Path)
			if err != nil {
				return errors.New(filepath.Base(it.Path) + " could not be opened")
			}
			defer f.Close()
			i, err := f.Stat()
			if err != nil || !i.Mode().IsRegular() {
				return errors.New("Only files can be sent. Pack a folder into one first")
			}
			kind := mime.TypeByExtension(filepath.Ext(it.Path))
			if kind == "" {
				kind = "application/octet-stream"
			}
			o.Files[id] = file{ID: id, FileName: filepath.Base(it.Path), Size: i.Size(), FileType: kind}
			open[id] = io.LimitReader(f, i.Size())
		}
		total += o.Files[id].Size
	}
	if len(o.Files) == 0 {
		return errors.New("Nothing was chosen to send")
	}
	c := s.client(d.ID, nil)
	defer c.CloseIdleConnections()
	post := func(u, kind string, body io.Reader, size int64) (*http.Response, error) {
		r, err := http.NewRequestWithContext(ctx, http.MethodPost, u, body)
		if err != nil {
			return nil, err
		}
		r.ContentLength = size
		if size == 0 {
			r.Body = http.NoBody
		}
		r.Header.Set("Content-Type", kind)
		res, err := c.Do(r)
		if err != nil {
			return nil, errors.New("It could not be reached. Is LocalSend still open there?")
		}
		return res, nil
	}
	b, err := json.Marshal(o)
	if err != nil {
		return err
	}
	res, err := post(address(d, "prepare-upload", nil), "application/json", bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNoContent { // a message it has read, so there is nothing left to move
		return nil
	}
	if res.StatusCode != http.StatusOK {
		return refused(res.StatusCode)
	}
	var t taken
	if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&t) != nil || t.SessionID == "" {
		return errors.New("It answered in a way Duskgrass doesn't understand")
	}
	var done int64
	count := func(n int) {
		if done += int64(n); step != nil {
			step(done, total)
		}
	}
	left := 0
	for id, f := range o.Files {
		token, ok := t.Files[id]
		if !ok {
			left++
			continue
		}
		u := address(d, "upload", url.Values{"sessionId": {t.SessionID}, "fileId": {id}, "token": {token}})
		res, err := post(u, "application/octet-stream", &counted{open[id], count}, f.Size)
		if err == nil {
			res.Body.Close()
			if res.StatusCode != http.StatusOK {
				err = refused(res.StatusCode)
			}
		}
		if err != nil {
			stop, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if r, e := http.NewRequestWithContext(stop, http.MethodPost, address(d, "cancel", url.Values{"sessionId": {t.SessionID}}), nil); e == nil {
				if res, e := c.Do(r); e == nil {
					res.Body.Close()
				}
			}
			return err
		}
	}
	if left > 0 {
		return errors.New("It left " + strconv.Itoa(left) + " of " + strconv.Itoa(len(o.Files)) + " behind; the rest arrived")
	}
	return nil
}

type counted struct {
	r    io.Reader
	tell func(int)
}

func (c *counted) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.tell(n)
	return n, err
}
