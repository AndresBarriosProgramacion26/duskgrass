//go:build windows && faults

// Builds that break on purpose, for test/fallback.ps1: go build -tags faults -ldflags "-X main.fault=<how>".
package main

import (
	"os"
	"time"
)

var fault string // start, page, hang, nopage or nobar; empty is a build that works

func init() { // the same waits as in daily use, only short
	proveAfter, proveAfterBreak, readyIn, pageIn = 20*time.Second, 40*time.Second, 35*time.Second, 25*time.Second
}

// faultSaid leaves what was about to be shown on the screen where the test can read it.
func faultSaid(msg string) {
	os.MkdirAll(data(""), 0o700)
	os.WriteFile(data("said.txt"), []byte(msg), 0o600)
}

func faultAt(stage string) {
	switch {
	case stage != fault:
	case stage == "start":
		os.Exit(2)
	case stage == "page": // dies partway, with its page already there
		time.AfterFunc(8*time.Second, func() { os.Exit(2) })
	case stage == "hang":
		time.Sleep(time.Hour)
	}
}

func faultURL(u string) string {
	if fault == "nopage" { // the bar still gets its page
		return "about:blank"
	}
	return u
}

func faultBarURL(u string) string {
	if fault == "nobar" { // the page over the grass still comes
		return "about:blank"
	}
	return u
}
