// Package loops keeps one background loop's failure from ending the whole program.
//
// Restarting is only for a loop in which every lock, down to the last thing it calls, is released by defer. A recovered
// panic that left a lock held would hang the program, which is worse than ending it. Any other loop gets Noting.
package loops

import (
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Tries is how often a broken loop is started again before it is left stopped.
const Tries = 5

// Restarting runs loop, and after a panic runs it again, waiting first and then twice as long each time. told hears
// where it broke and whether it will be tried again. A loop that returns by itself is done.
func Restarting(loop func(), first time.Duration, told func(where string, again bool)) {
	for try := 0; ; try++ {
		where := run(loop)
		if where == "" {
			return
		}
		told(where, try < Tries)
		if try >= Tries {
			return
		}
		time.Sleep(first << try)
	}
}

// Noting runs loop and tells where it broke. The panic goes on, as if nothing were here.
func Noting(loop func(), told func(where string)) {
	defer func() {
		if x := recover(); x != nil {
			told(site())
			panic(x)
		}
	}()
	loop()
}

func run(loop func()) (where string) {
	defer func() {
		if recover() != nil {
			where = site()
		}
	}()
	loop()
	return ""
}

// site is the file and line that panicked, and nothing of what it said, which may hold private words.
func site() string {
	pc := make([]uintptr, 32)
	frames := runtime.CallersFrames(pc[:runtime.Callers(1, pc)])
	panicked := false
	for {
		f, more := frames.Next()
		switch {
		case f.Function == "runtime.gopanic":
			panicked = true
		case panicked && !strings.HasPrefix(f.Function, "runtime."):
			return strings.ToLower(filepath.Base(f.File)) + ":" + strconv.Itoa(f.Line)
		}
		if !more {
			return "unknown"
		}
	}
}
