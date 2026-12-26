//go:build windows

package main

import (
	"time"

	"field/wind"
)

/*
The evening wind-down and the morning after, started from here while Duskgrass runs. The modes' own ModeExtras.exe still

	does everything: it shows the notice, waits for a game or a call, and remembers the answer. It also lets only one of
	itself ask at a time, so its scheduled tasks can stay as the way in for when Duskgrass is closed.
*/
func windDown() {
	var looked time.Time
	for ; ; time.Sleep(time.Minute) {
		now := time.Now().Round(0) // the clock on the wall, which also moves while the PC sleeps
		if since := now.Sub(looked); since >= 0 && since < wind.Every {
			continue
		}
		looked = now
		extras := beside("modes", "ModeExtras.exe")
		if !exists(extras) {
			continue
		}
		_, all := ini()
		if w := all["WindDown"]; wind.Due(now, w["time"], w["later"]) {
			run(extras, "winddown")
		}
		if exists(beside("modes", "winddown-before.txt")) { // a wind-down is on; ModeExtras knows when its morning is
			run(extras, "morning")
		}
	}
}
