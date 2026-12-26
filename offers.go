//go:build windows

package main

import (
	"context"
	"time"

	"field/copilot"
	"field/flow"
	"field/local"
	"field/missed"
	"field/past"
)

/* Help that is offered without being asked. The rules are in the package copilot; this gives it what is already measured,
   and puts its lines into the list of what waits. */

var watch copilot.Watch

// tidied is the day the list of what couldn’t be done was last rid of old entries, which happens here because this runs
// all day. Only watchPast calls notice.
var tidied string

// notice takes in one reading of how the PC is, from the one that watches what slows it.
func (h *hub) notice(v past.Load) {
	h.mu.Lock()
	off, hide := h.set.NoOffers, h.set.Hide
	h.mu.Unlock()
	if d := time.Now().Format(time.DateOnly); d != tidied {
		tidied = d
		missed.List(missedPath(), time.Now())
	}
	game := playing()
	if game { // the game gets the memory the model holds
		ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
		local.Rest(ctx)
		stop()
	}
	s := copilot.Seen{}
	if !off {
		s.Stuck, s.Memory = v.Stuck, v.Memory
		for _, d := range drives() {
			if !d.cloud {
				s.Disks = append(s.Disks, copilot.Disk{Name: d.Letter + ":", Free: d.Free, Size: d.Size})
			}
		}
	}
	calm.Lock()
	quiet := quietNow().On
	calm.Unlock()
	ring, changed := watch.Look(time.Now(), s, quiet || hide || game || holding())
	if ring && apart == "" {
		chime(0x40, "Duskgrass offers help. It is under what waits")
	}
	if changed {
		h.poke()
	}
}

// cameUp is what came up by itself on this PC: finished jobs, and offers of help.
func cameUp() []flow.Item {
	l := finishedJobs()
	for _, o := range watch.Offers() {
		l = append(l, flow.Item{Kind: "offer", Title: o.Title, Note: o.Note, Area: o.Area})
	}
	if v := newVersion(); v != "" {
		l = append(l, flow.Item{Kind: "offer", Title: "Duskgrass " + v + " is out", Note: "Get it from Settings when it suits you", Area: "settings"})
	}
	return append(append(append(append(l, warnings()...), lateRequests()...), budgetLines()...), nightlyLines()...)
}
