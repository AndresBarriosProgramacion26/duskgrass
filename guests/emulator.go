package guests

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Emulator is Android on this PC: Google's emulator from the Android SDK, run without a window of its own. Its apps
// open through scrcpy like a phone's, one window each. It needs a virtual machine feature of Windows, which nothing here
// switches on, and an emulator made beforehand with Android's own tools.
type Emulator struct {
	Program, Adb string
	Port         int           // its console port, so that it is never mistaken for another one
	Every        time.Duration // how often a start is looked at
	More         []string      // further arguments, for a machine that needs them
}

// FindEmulator looks for it in an Android SDK folder.
func FindEmulator(sdk, exe string) (Emulator, bool) {
	e := Emulator{Program: filepath.Join(sdk, "emulator", "emulator"+exe), Adb: filepath.Join(sdk, "platform-tools", "adb"+exe), Port: 5584, Every: 2 * time.Second}
	for _, p := range []string{e.Program, e.Adb} {
		if i, err := os.Stat(p); sdk == "" || err != nil || i.IsDir() {
			return Emulator{}, false
		}
	}
	return e, true
}

// Serial is its name to adb and scrcpy.
func (e Emulator) Serial() string { return "emulator-" + strconv.Itoa(e.Port) }

func (e Emulator) say(ctx context.Context, program string, args ...string) (string, error) {
	ctx, stop := context.WithTimeout(ctx, 20*time.Second)
	defer stop()
	c := exec.CommandContext(ctx, program, args...)
	c.WaitDelay = time.Second
	quiet(c)
	out, err := c.Output()
	return strings.TrimSpace(strings.ReplaceAll(string(out), "\r", "")), err
}

// Up says whether Android has finished starting.
func (e Emulator) Up(ctx context.Context) bool {
	s, err := e.say(ctx, e.Adb, "-s", e.Serial(), "shell", "getprop", "sys.boot_completed")
	return err == nil && s == "1"
}

// Start runs it unseen and waits until Android has started. One already up is left as it is.
func (e Emulator) Start(ctx context.Context) error {
	if e.Up(ctx) {
		return nil
	}
	out, err := e.say(ctx, e.Program, "-list-avds")
	var made []string // the list can have the emulator's own notes in it, which have spaces; names can't
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.ContainsAny(l, " |") {
			made = append(made, l)
		}
	}
	if err != nil || len(made) == 0 {
		return errors.New("No Android emulator has been made on this PC yet")
	}
	name := made[0]
	if slices.Contains(made, "duskgrass") {
		name = "duskgrass"
	}
	c := exec.Command(e.Program, append([]string{"-avd", name, "-port", strconv.Itoa(e.Port), "-no-window", "-no-boot-anim"}, e.More...)...)
	quiet(c)
	if c.Start() != nil {
		return errors.New("The Android emulator did not start")
	}
	ended := make(chan struct{})
	go func() { c.Wait(); close(ended) }()
	for {
		select {
		case <-ended:
			return errors.New("The Android emulator stopped as it started. It needs Windows Hypervisor Platform, which Duskgrass does not switch on by itself")
		case <-ctx.Done():
			c.Process.Kill()
			return errors.New("Android took too long to start, so it was stopped")
		case <-time.After(e.Every):
		}
		if e.Up(ctx) {
			return nil
		}
	}
}

// Stop shuts it down, as its own power button would.
func (e Emulator) Stop(ctx context.Context) error {
	if _, err := e.say(ctx, e.Adb, "-s", e.Serial(), "emu", "kill"); err != nil {
		return errors.New("Android is not running")
	}
	return nil
}
