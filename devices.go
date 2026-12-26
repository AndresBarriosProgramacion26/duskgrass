//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"
)

/* The PC's own devices, read and changed through devices.exe. That program knows the devices and their limits;
   this one passes on only a control from its last list, with a value inside the limits that list gave. */

type control struct {
	ID      string   `json:"id"`
	Device  string   `json:"device"`
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Unit    string   `json:"unit,omitempty"`
	Options []string `json:"options,omitempty"`
	Min     float64  `json:"min"`
	Max     float64  `json:"max"`
	Step    float64  `json:"step"`
	Value   any      `json:"value"` // nil: the device can't say, and nothing has set it yet
	Detail  string   `json:"detail,omitempty"`
}
type controlList struct {
	OK       bool       `json:"ok"`
	Error    string     `json:"error,omitempty"`
	Controls []control  `json:"controls"`
	Missing  []string   `json:"missing"`
	Wireless []wireless `json:"wireless"` // Bluetooth, only read
}

var known struct {
	sync.Mutex
	list []control
}

func devicesExe() string { return beside("devices", "devices.exe") }

func askDevices(args ...string) (l controlList, err error) {
	wait := 12 * time.Second
	if len(args) > 1 && strings.HasPrefix(args[1], "lights.") { // the memory's lights take a while
		wait = 40 * time.Second
	}
	ctx, stop := context.WithTimeout(context.Background(), wait)
	defer stop()
	c := exec.CommandContext(ctx, devicesExe(), args...)
	c.Dir = filepath.Dir(devicesExe())
	c.SysProcAttr = &windows.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	b, _ := c.Output() // it also explains a failure on its output
	if json.Unmarshal(b, &l) != nil {
		return l, errors.New("The devices did not answer")
	}
	if !l.OK {
		return l, errors.New("The device did not change: " + l.Error)
	}
	return l, nil
}

func listDevices() (controlList, error) {
	l, err := controlList{}, error(nil)
	if exists(devicesExe()) {
		l, err = askDevices("list")
	}
	if s := screenLight(); s != nil {
		l.Controls, err = append([]control{*s}, l.Controls...), nil
	}
	l.Wireless = bluetooth()
	if err == nil {
		known.Lock()
		known.list = l.Controls
		known.Unlock()
	}
	return l, err
}

// setDevice changes one control and returns it as it reads afterwards.
func setDevice(id string, value json.RawMessage) (*control, error) {
	if id == "screen.light" {
		return setScreenLight(value)
	}
	known.Lock()
	i := slices.IndexFunc(known.list, func(c control) bool { return c.ID == id })
	var c control
	if i >= 0 {
		c = known.list[i]
	}
	known.Unlock()
	if i < 0 || strings.HasPrefix(id, "mouse.") { // the mouse is shown but not changed until a change has been tried on it
		return nil, errUnknown
	}
	switch c.Type {
	case "switch":
		var v bool
		if json.Unmarshal(value, &v) != nil {
			return nil, errUnknown
		}
	case "choice":
		var v string
		if json.Unmarshal(value, &v) != nil || !slices.Contains(c.Options, v) {
			return nil, errUnknown
		}
		value = []byte(v)
	case "number":
		var v float64
		if json.Unmarshal(value, &v) != nil || math.IsNaN(v) || v < c.Min || v > c.Max {
			return nil, errUnknown
		}
	default:
		return nil, errUnknown
	}
	l, err := askDevices("set", id, string(value))
	if err != nil {
		return nil, err
	}
	for _, c := range l.Controls {
		if c.ID == id {
			return &c, nil
		}
	}
	return nil, errors.New("The device did not say what it is set to now")
}
