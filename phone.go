//go:build windows

package main

import (
	"encoding/base64"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"field/beam"
	"field/part"
	"field/yes"

	"rsc.io/qr"
)

/* A file to the phone: a code on the screen that the phone's camera opens. It asks every time, serves that one file on
   this network only, and closes after ten minutes. Only the page starts it: no AI is offered it. */

var sending struct {
	sync.Mutex
	share *beam.Share
	code  string
}

const phoneFor = 10 * time.Minute

var _ = plugIn(piece{
	Part: part.Part{ID: "phone", Name: "Send to phone", About: "A code on the screen lets your phone fetch a file you choose", Slot: part.Feature,
		Touches: &part.Touches{Leaves: []string{"a file you choose goes to the device that opens the code, on your own network"}}},
	actions: func() []action {
		return []action{
			{id: "phone-send", private: true, level: asks, plan: phonePlan},
			{id: "phone-stop", do: plain(func(string) error { stopPhone(); return nil })},
		}
	},
	routes: func(_ *hub, handle func(string, http.HandlerFunc), hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
		handle("GET /phone", func(w http.ResponseWriter, r *http.Request) {
			if hidden(w) {
				return
			}
			sending.Lock()
			defer sending.Unlock()
			if s := sending.share; s != nil && s.Open() {
				give(w, map[string]any{"name": s.Name, "url": s.URL, "code": sending.code, "until": s.Until.UnixMilli(), "times": s.Times()}, nil)
				return
			}
			give(w, map[string]any{}, nil)
		})
	},
	turned: func(on bool) {
		if !on {
			stopPhone()
		}
	},
})

func stopPhone() {
	sending.Lock()
	defer sending.Unlock()
	if sending.share != nil {
		sending.share.Stop()
		sending.share = nil
	}
}

func phonePlan(h *hub, path string) (yes.Question, func() error, error) {
	dir, err := folderPath(filepath.Dir(path))
	if err != nil {
		return yes.Question{}, nil, err
	}
	name := filepath.Base(path)
	if !goodName(name) {
		return yes.Question{}, nil, errUnknown
	}
	path = filepath.Join(dir, name)
	how := "It crosses the network locked, and the code holds the key"
	if i, err := os.Stat(path); err == nil && i.Size() > beam.MostSealed {
		how = "It is too large to lock, so someone listening on this network could read it"
	}
	q := yes.Question{Title: "Let your phone fetch this file?", Yes: "Show the code", Lines: []string{path,
		"Anyone on this network who sees the code can fetch it, for 10 minutes", how, "The first time, Windows may ask to allow it: choose private networks"}}
	return q, func() error {
		if apart != "" {
			return errTest
		}
		ip, err := beam.Home()
		if err != nil {
			return err
		}
		stopPhone()
		s, err := beam.Start(path, ip, phoneFor)
		if err != nil {
			return err
		}
		c, err := qr.Encode(s.URL, qr.M)
		if err != nil {
			s.Stop()
			return err
		}
		sending.Lock()
		sending.share, sending.code = s, base64.StdEncoding.EncodeToString(c.PNG())
		sending.Unlock()
		h.send("page", "phone")
		return nil
	}, nil
}
