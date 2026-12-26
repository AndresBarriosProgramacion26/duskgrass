//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"field/part"
	"field/world"
)

/* The world at a glance on one map (package world): news, official alerts and outbreaks from free feeds, each with who
   said it and when. It reads only when its page asks, never while a game has the screen, and sends nothing of this PC.
   What a feed says is shown and nothing more: there is no action for an AI that reads it. */

var theWorld = sync.OnceValue(func() *world.Store {
	agent := "Duskgrass"
	if version != "" {
		agent += "/" + version
	}
	if releaseRepo != "" { // the sites ask who is calling; this names the program, never the person
		agent += " (+https://github.com/" + releaseRepo + ")"
	}
	return &world.Store{File: data("world" + apart + ".json"), Cache: data(filepath.Join("world"+apart, "read.json")), Agent: agent, Client: world.Public()}
})

// readWorld asks the sources that are due, without holding up whoever asked.
func readWorld(again bool) {
	if playing() {
		return
	}
	s := theWorld()
	done := make(chan struct{})
	go noted("world", func() {
		defer close(done)
		ctx, stop := context.WithTimeout(context.Background(), time.Minute)
		defer stop()
		s.Refresh(ctx, again)
	})
	select { // long enough for the reading to have started, or for there to have been nothing to do
	case <-done:
	case <-time.After(150 * time.Millisecond):
	}
}

var _ = plugIn(piece{
	Part: part.Part{ID: "world", Name: "The world map", About: "News, official alerts and outbreaks on one map, each with who said it and when", Slot: part.Feature,
		Touches: &part.Touches{Net: []string{"internet"}}},
	routes: func(h *hub, handle func(string, http.HandlerFunc), hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
		handle("GET /world", func(w http.ResponseWriter, r *http.Request) {
			if hidden(w) {
				return
			}
			readWorld(r.URL.Query().Has("again"))
			give(w, theWorld().View(), nil)
		})
		post := func(path string, f func(id, address string, on bool) error) {
			handle("POST /world/"+path, func(w http.ResponseWriter, r *http.Request) {
				if hidden(w) {
					return
				}
				var b struct {
					ID, Address string
					On          bool
				}
				if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&b) != nil {
					http.Error(w, "bad request", 400)
					return
				}
				err := f(b.ID, b.Address, b.On)
				give(w, map[string]any{}, err)
			})
		}
		post("open", func(id, _ string, _ bool) error {
			link, ok := theWorld().Link(id)
			if !ok {
				return errors.New("That line has no page to open any more")
			}
			return openWeb(link)
		})
		post("source", func(id, _ string, on bool) error { return theWorld().Use(id, on) })
		post("add", func(_, address string, _ bool) error { return theWorld().Add(address) })
		post("drop", func(id, _ string, _ bool) error { return theWorld().Drop(id) })
	},
})
