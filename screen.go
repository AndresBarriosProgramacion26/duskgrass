//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"math"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

/* Two parts of the PC that devices.exe does not know: how bright the main screen is, which the screen itself is asked
   over its cable (DDC/CI), and which Bluetooth devices are paired. Only the brightness can be changed. */

var (
	dxva2  = windows.NewLazySystemDLL("dxva2.dll")
	oneAsk sync.Mutex // screens answer one question at a time
)

var errScreen = errors.New("The screen doesn't answer about its brightness")

func withScreen(f func(screen uintptr) bool) error {
	oneAsk.Lock()
	defer oneAsk.Unlock()
	m, _ := call(user32.NewProc("MonitorFromPoint"), 0, 1) // the main one
	var n uint32
	if r, ok := call(dxva2.NewProc("GetNumberOfPhysicalMonitorsFromHMONITOR"), m, uintptr(unsafe.Pointer(&n))); !ok || r == 0 || n == 0 || n > 8 {
		return errScreen
	}
	type physical struct {
		screen uintptr
		name   [128]uint16
	}
	l := make([]physical, n)
	if r, ok := call(dxva2.NewProc("GetPhysicalMonitorsFromHMONITOR"), m, uintptr(n), uintptr(unsafe.Pointer(&l[0]))); !ok || r == 0 {
		return errScreen
	}
	defer call(dxva2.NewProc("DestroyPhysicalMonitors"), uintptr(n), uintptr(unsafe.Pointer(&l[0])))
	if !f(l[0].screen) {
		return errScreen
	}
	return nil
}

func screenLight() *control {
	var low, now, high uint32
	if withScreen(func(s uintptr) bool {
		r, ok := call(dxva2.NewProc("GetMonitorBrightness"), s, uintptr(unsafe.Pointer(&low)), uintptr(unsafe.Pointer(&now)), uintptr(unsafe.Pointer(&high)))
		return ok && r != 0 && high > low
	}) != nil {
		return nil
	}
	return &control{ID: "screen.light", Device: "Screen", Name: "Screen brightness", Type: "number", Unit: "%", Min: 0, Max: 100, Step: 5,
		Value: math.Round(float64(now-low) * 100 / float64(high-low))}
}

func setScreenLight(value json.RawMessage) (*control, error) {
	var v float64
	if json.Unmarshal(value, &v) != nil || !(v >= 0 && v <= 100) {
		return nil, errUnknown
	}
	err := withScreen(func(s uintptr) bool {
		var low, now, high uint32
		if r, ok := call(dxva2.NewProc("GetMonitorBrightness"), s, uintptr(unsafe.Pointer(&low)), uintptr(unsafe.Pointer(&now)), uintptr(unsafe.Pointer(&high))); !ok || r == 0 || high <= low {
			return false
		}
		r, ok := call(dxva2.NewProc("SetMonitorBrightness"), s, uintptr(low+uint32(v/100*float64(high-low)+.5)))
		return ok && r != 0
	})
	if err != nil {
		return nil, err
	}
	return &control{ID: "screen.light", Device: "Screen", Name: "Screen brightness", Type: "number", Unit: "%", Min: 0, Max: 100, Step: 5, Value: v}, nil
}

type wireless struct {
	Name string `json:"name"`
	On   bool   `json:"on"`
}

func bluetooth() []wireless {
	l := []wireless{}
	bt := windows.NewLazySystemDLL("bthprops.cpl")
	ask := struct {
		size                                           uint32
		paired, remembered, unknown, connected, search int32
		time                                           uint8
		radio                                          uintptr
	}{paired: 1, remembered: 1, connected: 1}
	ask.size = uint32(unsafe.Sizeof(ask))
	type device struct {
		size                          uint32
		address                       uint64
		class                         uint32
		connected, remembered, paired int32
		seen, used                    [8]uint16
		name                          [248]uint16
	}
	d := device{}
	d.size = uint32(unsafe.Sizeof(d))
	h, ok := call(bt.NewProc("BluetoothFindFirstDevice"), uintptr(unsafe.Pointer(&ask)), uintptr(unsafe.Pointer(&d)))
	if !ok || h == 0 {
		return l
	}
	defer call(bt.NewProc("BluetoothFindDeviceClose"), h)
	for range 40 {
		if n := windows.UTF16ToString(d.name[:]); n != "" && d.paired != 0 {
			l = append(l, wireless{n, d.connected != 0})
		}
		d = device{size: uint32(unsafe.Sizeof(d))}
		if r, _ := call(bt.NewProc("BluetoothFindNextDevice"), h, uintptr(unsafe.Pointer(&d))); r == 0 {
			break
		}
	}
	return l
}
