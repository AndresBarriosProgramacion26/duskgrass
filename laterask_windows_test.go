//go:build windows

package main

import (
	"testing"
	"time"

	"field/learn"
)

func TestAQuestionWaitsWhileWhatWasOpenedCoversIt(t *testing.T) {
	was := onDesktop.Load()
	defer onDesktop.Store(was)
	onDesktop.Store(true)
	asked := make(chan bool, 2)
	ask := func() { asked <- true }

	askWhenSeen([]learn.Key{{Action: "mute"}}, ask)
	if len(asked) != 1 {
		t.Fatal("nothing covers Duskgrass after a mute, so it is asked at once")
	}
	<-asked
	askWhenSeen([]learn.Key{{Action: "app", Name: "Example"}}, ask)
	if len(asked) != 0 {
		t.Fatal("it was asked behind the program")
	}
	cameBack()
	select {
	case <-asked:
	case <-time.After(5 * time.Second):
		t.Fatal("not asked on the way back")
	}
	cameBack()
	if len(asked) != 0 {
		t.Fatal("asked twice")
	}
}
