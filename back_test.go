//go:build windows

package main

import (
	"testing"
	"time"
)

func TestAbsence(t *testing.T) {
	at := time.Date(2026, 12, 23, 23, 0, 0, 0, time.UTC)
	var a absence
	look := func(after, idle time.Duration) (time.Time, bool) { return a.look(at.Add(after), idle) }
	if _, back := look(0, 0); back {
		t.Fatal("back without having left")
	}
	if _, back := look(5*time.Second, 10*time.Minute); back {
		t.Fatal("ten quiet minutes is not away")
	}
	look(10*time.Second, 40*time.Minute)
	left, back := look(15*time.Second, time.Second)
	if !back || !left.Equal(at.Add(10*time.Second-40*time.Minute)) {
		t.Fatal("did not notice the return", left, back)
	}
	if _, back = look(20*time.Second, 0); back {
		t.Fatal("said twice")
	}
	left, back = look(8*time.Hour, time.Second) // it slept
	if !back || !left.Equal(at.Add(20*time.Second)) {
		t.Fatal("did not notice the sleep", left, back)
	}
}
