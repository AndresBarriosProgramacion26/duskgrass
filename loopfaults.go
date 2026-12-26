//go:build windows

package main

import (
	"context"
	"time"

	"field/loops"
	"field/vitals"
)

/* What happens when a background loop breaks, see package loops. */

// noteFault counts it in Duskgrass's own record of errors, at once, as the program may be about to stop.
func noteFault(loop, where string) {
	vitals.Failed("loop." + loop + ":" + where)
	vitals.Save(healthPath(), !readSettings().NoHealth)
}

// restarted runs a loop that may safely be started again. what names it for the person, who is told the first time it breaks
// and when it is given up.
func restarted(loop, what string, f func()) {
	told := false
	loops.Restarting(f, time.Minute, func(where string, again bool) {
		noteFault(loop, where)
		note := "It broke and is being started again."
		if !again {
			note = "It kept breaking and stays off until Duskgrass starts again."
		} else if told {
			return
		}
		told = true
		jobs.start(what, "", onlyWords(func(context.Context, func(int64, int64)) (string, error) { return note, nil }))
	})
}

// noted runs a loop whose break still ends Duskgrass, and writes down where.
func noted(loop string, f func()) {
	loops.Noting(f, func(where string) { noteFault(loop, where) })
}
