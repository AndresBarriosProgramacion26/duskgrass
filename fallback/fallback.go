// Package fallback keeps the last build that ran well beside the one in use, so that a build which fails to start gives way
// to it by itself. It knows nothing about Windows.
package fallback

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const mark = "-good"

// Path is where the last good copy of the program lies: beside it, so that both read the same data folder.
func Path(exe string) string {
	ext := filepath.Ext(exe)
	name := strings.TrimSuffix(exe, ext)
	if strings.HasSuffix(name, mark) {
		return exe
	}
	return name + mark + ext
}

// Real is the program's own name when it is asked from the good copy, so that nothing is set up to start the copy for good.
func Real(exe string) string {
	ext := filepath.Ext(exe)
	if name, ok := strings.CutSuffix(strings.TrimSuffix(exe, ext), mark); ok && isFile(name+ext) {
		return name + ext
	}
	return exe
}

// Choice is what follows when the program ends.
type Choice int

const (
	Stay   Choice = iota // the plain desktop
	Again                // the same build once more
	GoBack               // the last good build
)

const (
	tries  = 3                // a build comes back this often
	short  = 10 * time.Minute // within this time, when there is nothing better to go to
	aDay   = 24 * time.Hour   // within this time, when another build ran well before it
	layout = "%d %s\n"        // when, and which build
)

// Next says what follows and notes the break in the file at log. broke: it did not end by the person's wish. saidWhy: it
// told the person why it can't run, so trying it again gives the same.
//
// A build that differs from the last good one gets few tries in a whole day, so that one which dies only now and then is
// left too. A build with nothing to go back to gets few tries in a short time, so that a fault can never lock the person out.
func Next(exe string, broke, saidWhy bool, log string, now time.Time) Choice {
	if !broke {
		return Stay
	}
	other := Other(exe)
	today, lately, lines := breaks(exe, log, now)
	if other && (saidWhy || today >= tries) {
		return GoBack
	}
	if saidWhy || lately >= tries {
		return Stay
	}
	lines = append(lines, fmt.Sprintf(layout, now.Unix(), id(exe)))
	err := os.MkdirAll(filepath.Dir(log), 0o700)
	if err == nil {
		err = os.WriteFile(log, []byte(strings.Join(lines, "")), 0o600)
	}
	switch {
	case err == nil:
		return Again
	case other: // the tries can't be counted, so none is risked
		return GoBack
	}
	return Stay
}

// Other says whether there is a good copy to go back to that differs from this build.
func Other(exe string) bool {
	good := Path(exe)
	return good != exe && isFile(good) && !same(good, exe)
}

// Broke says whether this build broke within the last day.
func Broke(exe, log string, now time.Time) bool {
	today, _, _ := breaks(exe, log, now)
	return today > 0
}

// breaks counts this build's breaks in the last day and the last short time, and returns the last day's lines of all builds.
func breaks(exe, log string, now time.Time) (today, lately int, lines []string) {
	b, _ := os.ReadFile(log)
	me := id(exe)
	for _, l := range strings.Split(string(b), "\n") {
		at, which, ok := strings.Cut(l, " ")
		n, err := strconv.ParseInt(at, 10, 64)
		age := now.Sub(time.Unix(n, 0)).Abs()
		if !ok || err != nil || age >= aDay {
			continue
		}
		lines = append(lines, l+"\n")
		if which == me {
			today++
			if age < short {
				lately++
			}
		}
	}
	return today, lately, lines
}

// id tells one build from another without reading all of it.
func id(exe string) string {
	i, err := os.Stat(exe)
	if err != nil {
		return "?"
	}
	return fmt.Sprintf("%s/%d/%d", filepath.Base(exe), i.Size(), i.ModTime().UnixNano())
}

func isFile(p string) bool {
	i, err := os.Stat(p)
	return err == nil && i.Mode().IsRegular()
}

// Keep makes the program the last good one. A copy that is cut off leaves the earlier one as it was.
func Keep(exe string) error {
	good := Path(exe)
	if good == exe {
		return nil
	}
	if !same(good, exe) {
		if err := copyOver(exe, good); err != nil {
			return err
		}
	}
	return os.WriteFile(good+note, []byte(id(good)), 0o600)
}

func copyOver(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to+".new", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o700)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err == nil {
		err = out.Sync()
	}
	if c := out.Close(); err == nil {
		err = c
	}
	if err != nil {
		return err
	}
	return os.Rename(to+".new", to)
}

// same says whether two files hold the same. A file that can't be read is not the same as anything.
func same(a, b string) bool {
	x, err := os.ReadFile(a)
	if err != nil {
		return false
	}
	y, err := os.ReadFile(b)
	return err == nil && bytes.Equal(x, y)
}
