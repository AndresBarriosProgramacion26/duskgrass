//go:build windows

package main

import (
	"context"
	"net/http"
	"sync/atomic"
	"time"

	"field/update"
)

/* A quiet line when a newer release is out. Only a released build looks: the version and the repository are put into it
   when it is built. It asks GitHub for the list of releases and sends nothing else. It downloads and installs nothing;
   the button opens the release's page. Settings switches it off. */

var version, releaseRepo string // -ldflags "-X main.version=v0.1.0 -X main.releaseRepo=owner/name"

var newRelease atomic.Value // the newer release's tag, a string

func newVersion() string {
	s, _ := newRelease.Load().(string)
	return s
}

func releasePage() string { return "https://github.com/" + releaseRepo + "/releases" }

func (h *hub) lookForVersion() {
	if releaseRepo == "" || version == "" || apart != "" {
		return
	}
	client := &http.Client{Timeout: 20 * time.Second}
	var last time.Time
	for {
		time.Sleep(2 * time.Minute) // not while everything else is starting
		off := h.updatesOff()
		if off || playing() || time.Since(last) < 24*time.Hour {
			if off && newVersion() != "" {
				newRelease.Store("")
				h.poke()
			}
			continue
		}
		last = time.Now()
		tag, err := update.Latest(context.Background(), client, "https://api.github.com", releaseRepo)
		if err == nil && update.Newer(version, tag) && tag != newVersion() {
			newRelease.Store(tag)
			h.poke()
		}
	}
}

func (h *hub) updatesOff() bool {
	h.mu.Lock()
	defer h.mu.Unlock() // lookForVersion may be started again after a break
	return h.set.NoUpdates
}
