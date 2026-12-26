//go:build windows

package main

import (
	"os/exec"
	"testing"
	"time"

	"field/year"
)

func TestSomebodyIsHere(t *testing.T) {
	if d := idle(); d < 0 || d > 50*24*time.Hour {
		t.Error(d)
	}
}

// The record has to answer the question as it is asked, on a PC in any language.
func TestWindowsKnowsWhenItWasOn(t *testing.T) {
	log, err := exec.Command("wevtutil.exe", "qe", "System", "/q:"+year.Query, "/f:xml").Output()
	if err != nil {
		t.Skip("no event log here: ", err)
	}
	b, now := &year.Book{}, time.Now()
	if err := b.Before(string(log), now); err != nil {
		t.Fatal(err)
	}
	l, _ := b.Lines(now)
	t.Log(len(log), "bytes,", len(l), "days")
	if len(log) > 0 && len(l) == 0 {
		t.Log("only today is in it")
	}
}
