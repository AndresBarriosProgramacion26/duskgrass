//go:build windows

package main

import (
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	"field/clip"
	"field/part"

	"golang.org/x/sys/windows/registry"
)

/* What was copied, to paste it again. It is kept in memory only, on this PC only, and no AI is ever given it. */

var copies clip.List

// This file is the whole of the part on Duskgrass's side.
var _ = plugIn(piece{
	Part: part.Part{ID: "copied", Name: "What was copied", About: "The last things you copied, to paste again. Kept in memory only", Slot: part.Feature,
		Touches: &part.Touches{Uses: []string{"clipboard"}}},
	actions: func() []action {
		return []action{
			{id: "copied-use", private: true, do: plain(copyAgain)},
			{id: "copied-forget", private: true, do: plain(forgetCopy)},
			{id: "copied-keep", do: plain(switchCopies)},
		}
	},
	routes: copyRoutes,
	start:  watchCopies,
	turned: func(on bool) {
		if on = on && apart == "" && wantsCopies(); on || apart == "" {
			keepCopies(on) // off forgets what was kept
		}
	},
})

// listening is held while the switch is turned, so that two turns can't leave two listeners.
var listening struct {
	sync.Mutex
	stop func()
}

// keepCopies turns the list on or off. Off forgets everything.
func keepCopies(on bool) error {
	listening.Lock()
	defer listening.Unlock()
	if on && listening.stop == nil && apart == "" { // a test doesn't read what the person copies
		stop, err := clip.Listen(func(text string) { copies.Add(text, time.Now()) })
		if err != nil {
			return err
		}
		listening.stop = stop
	}
	if !on && listening.stop != nil {
		listening.stop()
		listening.stop = nil
	}
	copies.Switch(on)
	return nil
}

// wantsCopies is what the person chose here, or else what they have chosen for Windows' own list.
func wantsCopies() bool {
	var c struct {
		On bool `json:"on"`
	}
	b, err := os.ReadFile(data("copies.json"))
	if !os.IsNotExist(err) { // a choice that can't be read is no yes
		return err == nil && json.Unmarshal(b, &c) == nil && c.On
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Clipboard`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("EnableClipboardHistory")
	return err == nil && v == 1
}

// watchCopies begins as the person wants it, and then drops what is too old for as long as Duskgrass runs.
func watchCopies() {
	if apart == "" && partOn("copied") && wantsCopies() {
		keepCopies(true) // if Windows refuses, the page shows it as off
	}
	for range time.Tick(20 * time.Second) {
		copies.Tidy(time.Now())
	}
}

func switchCopies(name string) error {
	if name != "on" && name != "off" {
		return errUnknown
	}
	if err := keepCopies(name == "on"); err != nil || apart != "" {
		return err
	}
	return writeFile(data("copies.json"), []byte(`{"on":`+strconv.FormatBool(name == "on")+`}`))
}

func copyAgain(name string) error {
	id, _ := strconv.Atoi(name)
	text, ok := copies.Text(id)
	if !ok {
		return errUnknown
	}
	return clip.Put(text, clip.Secret(text))
}

func forgetCopy(name string) error {
	if name == "all" {
		copies.Forget(0)
		return nil
	}
	id, err := strconv.Atoi(name)
	if err != nil || id <= 0 {
		return errUnknown
	}
	copies.Forget(id)
	return nil
}

func copyRoutes(_ *hub, handle func(string, http.HandlerFunc), hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	handle("GET /copied", func(w http.ResponseWriter, r *http.Request) {
		if !hidden(w) {
			give(w, map[string]any{"on": copies.On(), "list": copies.Items(time.Now())}, nil)
		}
	})
}
