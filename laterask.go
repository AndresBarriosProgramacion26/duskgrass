//go:build windows

package main

// A question about what was just asked for waits while the thing that was asked for covers Duskgrass: asked at once, it
// would sit unseen behind that window and could run out there. It is asked the next time Duskgrass is brought over.

import (
	"slices"
	"sync"
	"sync/atomic"

	"field/learn"
)

var (
	onDesktop atomic.Bool // Duskgrass is the desktop, so what it opens lands over it
	seenAsk   struct {
		sync.Mutex
		ask func()
	}
)

// covers says whether doing these opens a window over Duskgrass.
func covers(keys []learn.Key) bool {
	return slices.ContainsFunc(keys, func(k learn.Key) bool {
		return k.Action == "app" || k.Action == "game" || k.Action == "web" || k.Action == "phone" || k.Action == "mode"
	})
}

// askWhenSeen asks now, or keeps the question until the person is back. Only the newest one is kept.
func askWhenSeen(keys []learn.Key, ask func()) {
	if !onDesktop.Load() || !covers(keys) {
		ask()
		return
	}
	seenAsk.Lock()
	seenAsk.ask = ask
	seenAsk.Unlock()
}

// cameBack is told when Duskgrass has been brought over.
func cameBack() {
	seenAsk.Lock()
	ask := seenAsk.ask
	seenAsk.ask = nil
	seenAsk.Unlock()
	if ask != nil {
		go ask() // asking tells the page, which must not happen on the window's own thread
	}
}
