//go:build windows

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"field/guests"
	"field/projects"
	"field/yes"
)

/* Software from other systems, under the same names and the same box as Windows' own: an app on the owner's Android
   phone, and a project in a Linux container of its own. Linux programs installed in WSL need nothing here, because
   Windows lists them with the rest. Nothing of this runs until it is asked for, and nothing is installed by it. */

func guestActions() []action {
	return []action{
		{id: "phone", words: "open an app from the owner's Android phone in a window on this PC. Name is the app's name. Only when the owner speaks of their phone", private: true, do: plain(openPhoneApp)},
		{id: "android", words: "open an Android app on this PC itself, in a window of its own, from the Android emulator. Name is the app's name. Only when the owner says Android. It asks first", private: true, level: asks, plan: androidPlan},
		{id: "android-stop", words: "shut down the Android emulator on this PC. It asks first", private: true, level: asks, plan: androidStopPlan},
		{id: "project", words: "start one of the owner's projects in a container of its own, to work on it or to use what it serves. Name is the project's folder name. It asks first", private: true, level: asks, plan: projectPlan},
		{id: "project-stop", words: "stop a project that was started, name is the project's folder name", private: true, do: plain(stopProject)},
	}
}

var phone struct {
	sync.Mutex
	apps []guests.App // read when the phone was last asked for, and only kept in memory
}

func thePhone() (guests.Phone, error) {
	p, err := exec.LookPath("scrcpy")
	if err != nil {
		return guests.Phone{}, errors.New("The program that shows the phone, scrcpy, is not installed")
	}
	return guests.Phone{Scrcpy: p}, nil
}

func openPhoneApp(name string) error {
	p, err := thePhone()
	if err != nil {
		return err
	}
	l, err := p.Apps(context.Background())
	if err != nil {
		return err
	}
	phone.Lock()
	phone.apps = l
	phone.Unlock()
	a, err := guests.Find(l, name)
	if err != nil {
		return err
	}
	return p.Open(context.Background(), a)
}

// openKnownPhoneApp opens a name Windows doesn't have when the phone listed it earlier, so that one box finds both.
// It never goes to look for a phone by itself.
func openKnownPhoneApp(name string) error {
	phone.Lock()
	a, err := guests.Find(phone.apps, name)
	phone.Unlock()
	if err != nil {
		return err
	}
	p, err := thePhone()
	if err != nil {
		return err
	}
	return p.Open(context.Background(), a)
}

// onlyOnPhone gives the phone's app a name would open when no program on this PC answers to it.
func onlyOnPhone(name string) (guests.App, bool) {
	want := strings.ToLower(strings.TrimSpace(name))
	if _, cmd := appCommands(); cmd[name] != "" || want == "" ||
		slices.ContainsFunc(installedNames(), func(n string) bool { return strings.Contains(strings.ToLower(n), want) }) {
		return guests.App{}, false
	}
	phone.Lock()
	defer phone.Unlock()
	a, err := guests.Find(phone.apps, name)
	return a, err == nil
}

// openPhoneNamed opens exactly that app of the phone.
func openPhoneNamed(a guests.App) error {
	p, err := thePhone()
	if err != nil {
		return err
	}
	return p.Open(context.Background(), a)
}

/* ---------- Android on this PC ---------- */

func theEmulator() (guests.Emulator, error) {
	sdk := os.Getenv("ANDROID_HOME")
	if sdk == "" {
		sdk = filepath.Join(os.Getenv("LOCALAPPDATA"), "Android", "Sdk") // where Android Studio puts it
	}
	e, ok := guests.FindEmulator(sdk, ".exe")
	if !ok {
		return e, errors.New("The Android emulator is not installed on this PC")
	}
	return e, nil
}

// androidPlan asks, then starts Android if it has to, which takes a while, and opens the app.
func androidPlan(_ *hub, name string) (q yes.Question, run func() error, err error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return q, nil, errors.New("Which app?")
	}
	e, err := theEmulator()
	if err != nil {
		return q, nil, err
	}
	p, err := thePhone() // scrcpy, which shows a device's apps whether it is a phone or an emulator
	if err != nil {
		return q, nil, err
	}
	p.Serial, p.Adb = e.Serial(), e.Adb
	q = yes.Question{Title: "Open " + name + " on Android?", Yes: "Open it", Lines: []string{
		"Android runs on this PC in a virtual machine, and keeps several GB of memory until it is stopped",
		"Some games' anti-cheat can object to virtual machine software"}}
	return q, func() error {
		jobs.start("Opening "+name+" on Android", "", onlyWords(func(ctx context.Context, _ func(int64, int64)) (string, error) {
			wait, stop := context.WithTimeout(ctx, 5*time.Minute)
			defer stop()
			if err := e.Start(wait); err != nil {
				return "", err
			}
			l, err := p.Apps(ctx)
			if err != nil {
				return "", err
			}
			a, err := guests.Find(l, name)
			if err != nil {
				return "", err
			}
			return a.Name + " is open", p.Open(ctx, a)
		}))
		return nil
	}, nil
}

func androidStopPlan(_ *hub, _ string) (q yes.Question, run func() error, err error) {
	e, err := theEmulator()
	if err != nil {
		return q, nil, err
	}
	q = yes.Question{Title: "Shut Android down?", Yes: "Shut it down", Lines: []string{"Its open apps close"}}
	return q, func() error { return e.Stop(context.Background()) }, nil
}

/* ---------- projects ---------- */

func projectsRoot() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "Projects")
}

// engine is Podman inside WSL, so that a project stays the same on a Duskgrass that runs on Linux.
func engine() (projects.Engine, error) {
	wsl, ok := projects.WSL(os.Getenv("ProgramW6432"))
	if !ok {
		return projects.Engine{}, errors.New("Projects need WSL, Linux inside Windows, and it is not set up on this PC. Duskgrass does not switch it on: it is virtual machine software, which some games' anti-cheat can refuse to run beside")
	}
	e := projects.Engine{Argv: []string{wsl, "--exec", "podman"}, Path: projects.WSLPath, Run: projects.Command}
	ctx, stop := context.WithTimeout(context.Background(), time.Minute) // WSL may have to start
	defer stop()
	if _, err := projects.Command(ctx, append(e.Argv[:3:3], "--version")); err != nil {
		return e, errors.New("Projects need Podman inside Linux (WSL), and it is not there yet")
	}
	return e, nil
}

func projectPlan(_ *hub, name string) (q yes.Question, run func() error, err error) {
	p, err := projects.Read(projectsRoot(), name)
	if err != nil {
		return q, nil, err
	}
	e, err := engine()
	if err != nil {
		return q, nil, err
	}
	q = yes.Question{Title: "Start the project " + p.Name + "?", Yes: "Start it", Lines: []string{"In a container made from " + p.Image}}
	here := e.HasImage(context.Background(), p)
	if !here {
		q.Lines = append(q.Lines, "That image is not on this PC yet, so it is downloaded first. It can be large")
	}
	q.Lines = append(q.Lines, "It can change the files in the project's folder, and no other folder. It can use the network")
	q.Lines = append(q.Lines, "It runs in WSL, a virtual machine. Some games' anti-cheat can refuse to run beside virtual machine software")
	if p.Start != "" {
		q.Lines = append(q.Lines, "Runs inside it: "+p.Start)
	}
	if len(p.Ports) > 0 {
		var l []string
		for _, n := range p.Ports {
			l = append(l, "127.0.0.1:"+strconv.Itoa(n))
		}
		q.Lines = append(q.Lines, "Answers on this PC only, at "+strings.Join(l, " and "))
	}
	return q, func() error {
		jobs.start("Starting "+p.Name, "", onlyWords(func(ctx context.Context, _ func(int64, int64)) (string, error) {
			if !e.HasImage(ctx, p) {
				if here { // the yes did not speak of a download
					return "", errors.New("Its image is gone. Ask again")
				}
				if err := e.Pull(ctx, p); err != nil {
					return "", err
				}
			}
			if err := e.Up(ctx, p); err != nil {
				return "", err
			}
			return p.Name + " is running", nil
		}))
		return nil
	}, nil
}

func stopProject(name string) error {
	e, err := engine()
	if err != nil {
		return err
	}
	ctx, stop := context.WithTimeout(context.Background(), time.Minute)
	defer stop()
	for _, n := range e.Running(ctx) {
		if strings.EqualFold(n, strings.TrimSpace(name)) {
			return e.Down(ctx, n)
		}
	}
	return errors.New("That project is not running")
}
