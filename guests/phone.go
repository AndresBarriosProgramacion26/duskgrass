package guests

import (
	"context"
	"errors"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// Phone is the owner's Android phone, reached with scrcpy (Apache-2.0): an app runs on the phone, on a screen of its
// own that is never shown there, and appears here as a window. The phone needs USB debugging on.
type Phone struct {
	Scrcpy string // the program
	Serial string // which device, when there may be more than one; empty for the only one
	Adb    string // the adb to use with it, so that two versions don't stop each other; empty for scrcpy's own
}

func (p Phone) command(ctx context.Context, args ...string) *exec.Cmd {
	if p.Serial != "" {
		args = append([]string{"--serial=" + p.Serial}, args...)
	}
	c := exec.CommandContext(ctx, p.Scrcpy, args...)
	if p.Adb != "" {
		c.Env = append(c.Environ(), "ADB="+p.Adb)
	}
	quiet(c)
	return c
}

// A line of scrcpy's list: " * Name    package" for the phone's own apps, " - Name    package" for added ones. A long
// name has its package on the next line.
var (
	appLine  = regexp.MustCompile(`^ [*-] (.+?)\s+([A-Za-z][A-Za-z0-9_]*(?:\.[A-Za-z0-9_]+)+)\s*$`)
	longName = regexp.MustCompile(`^ [*-] (.+?)\s*$`)
	longID   = regexp.MustCompile(`^\s{4,}([A-Za-z][A-Za-z0-9_]*(?:\.[A-Za-z0-9_]+)+)\s*$`)
)

// readApps reads what `scrcpy --list-apps` prints.
func readApps(out string) (l []App) {
	name := "" // of a long one, until its package comes
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if m := longID.FindStringSubmatch(line); m != nil && name != "" {
			l, name = append(l, App{name, m[1]}), ""
			continue
		}
		name = ""
		if m := appLine.FindStringSubmatch(line); m != nil {
			l = append(l, App{m[1], m[2]})
		} else if m := longName.FindStringSubmatch(line); m != nil {
			name = m[1]
		}
	}
	return l
}

func (p Phone) Apps(ctx context.Context) ([]App, error) {
	ctx, stop := context.WithTimeout(ctx, 40*time.Second) // reading names takes some seconds
	defer stop()
	c := p.command(ctx, "--list-apps")
	out, err := c.CombinedOutput()
	l := readApps(string(out))
	if len(l) == 0 {
		if err != nil {
			return nil, errors.New("The phone didn't answer. Is it plugged in, with USB debugging on?")
		}
		return nil, errors.New("The phone listed no apps")
	}
	return l, nil
}

// openArgs is how one app gets a window of its own.
func openArgs(a App) []string {
	return []string{"--new-display", "--start-app=" + a.ID, "--window-title=" + a.Name}
}

func (p Phone) Open(_ context.Context, a App) error {
	c := p.command(context.Background(), openArgs(a)...)
	if err := c.Start(); err != nil {
		return errors.New("scrcpy did not start")
	}
	ended := make(chan error, 1)
	go func() { ended <- c.Wait() }()
	select {
	case err := <-ended: // it ends at once when the phone isn't there or is too old for a second screen
		if err != nil {
			return errors.New("The phone could not open it")
		}
	case <-time.After(3 * time.Second):
	}
	return nil
}
