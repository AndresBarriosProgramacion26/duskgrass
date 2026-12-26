//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unsafe"

	"field/wlan"

	"golang.org/x/sys/windows"
)

/* Joining a Wi-Fi network for the first time. The password goes straight to Windows, which keeps it as it always does;
   Duskgrass doesn't store it, write it to its log or give it to the AI. */

// Near is a network in range that this PC doesn't know yet.
type Near struct {
	Name   string `json:"name"`
	Signal int    `json:"signal"`
	Locked bool   `json:"locked"`         // it needs a password
	Keep   string `json:"keep,omitempty"` // why it can't be joined from here
	ssid   []byte
	auth   uint32
}

// newNetworks looks around. seen is false when Windows doesn't let Duskgrass see what is in range.
func newNetworks(scan bool) (l []Near, has, seen bool) {
	l = []Near{}
	has = withWifi(func(h uintptr, a *windows.GUID) {
		if scan {
			call(wlanAPI.NewProc("WlanScan"), h, ptr(a), 0, 0, 0)
			time.Sleep(4 * time.Second) // Windows gives itself this long
		}
		type network struct {
			profile                           [256]uint16
			ssidLen                           uint32
			ssid                              [32]byte
			kind, stations, can, reason, phys uint32
			phy                               [8]uint32
			more, signal, locked, auth        uint32
			cipher, flags, reserved           uint32
		}
		var near *struct {
			n, _  uint32
			first network
		}
		if r, _ := call(wlanAPI.NewProc("WlanGetAvailableNetworkList"), h, ptr(a), 0, 0, uintptr(unsafe.Pointer(&near))); r != 0 || near == nil {
			return
		}
		seen = true
		defer call(wlanAPI.NewProc("WlanFreeMemory"), uintptr(unsafe.Pointer(near)))
		for _, n := range unsafe.Slice(&near.first, near.n) {
			if n.profile[0] != 0 || n.ssidLen == 0 || n.ssidLen > 32 { // known already, or it hides its name
				continue
			}
			x := Near{Signal: int(n.signal), Locked: n.auth != wlan.Open, ssid: slices.Clone(n.ssid[:n.ssidLen]), auth: n.auth}
			if x.Name = wlan.Name(x.ssid); !wlan.Can(n.auth) || n.auth == wlan.Open && n.locked != 0 {
				x.Keep = "It needs more than a password, so Windows has to join it"
			}
			if i := slices.IndexFunc(l, func(o Near) bool { return o.Name == x.Name }); i < 0 {
				l = append(l, x)
			} else if x.Signal > l[i].Signal {
				l[i] = x
			}
		}
	})
	slices.SortStableFunc(l, func(a, b Near) int { return b.Signal - a.Signal })
	return l, has, seen
}

func joinNew(name, password string) error {
	if apart != "" {
		return errors.New("Not in a test")
	}
	l, _, _ := newNetworks(false)
	i := slices.IndexFunc(l, func(n Near) bool { return n.Name == name })
	if i < 0 {
		return errors.New("It is not in range any more")
	}
	if l[i].Keep != "" {
		return errors.New(l[i].Keep)
	}
	note, err := wlan.Profile(l[i].ssid, l[i].auth, password)
	if err != nil {
		return err
	}
	err = errors.New("Windows did not accept it")
	withWifi(func(h uintptr, a *windows.GUID) {
		var reason uint32
		if r, _ := call(wlanAPI.NewProc("WlanSetProfile"), h, ptr(a), 0, uintptr(unsafe.Pointer(u16(note))), 0, 0, 0, ptr(&reason)); r != 0 {
			return
		}
		if err = joinWifi(name); err == nil {
			for range 40 {
				time.Sleep(400 * time.Millisecond)
				if now, _, _ := wifi(); slices.ContainsFunc(now, func(w Wifi) bool { return w.Name == name && w.On }) {
					return
				}
			}
			err = errors.New("It did not connect. Look at the password again")
		}
		call(wlanAPI.NewProc("WlanDeleteProfile"), h, ptr(a), uintptr(unsafe.Pointer(u16(name))), 0) // a wrong password is not kept
	})
	return err
}

func wifiRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /wifi", func(w http.ResponseWriter, r *http.Request) {
		if !hidden(w) {
			l, has, seen := newNetworks(r.URL.Query().Get("scan") == "1")
			give(w, map[string]any{"list": l, "has": has, "seen": seen}, nil)
		}
	})
	mux.HandleFunc("POST /wifi", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Name, Password string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&b) != nil || strings.TrimSpace(b.Name) == "" {
			http.Error(w, "bad request", 400)
			return
		}
		if err := joinNew(b.Name, b.Password); err != nil {
			http.Error(w, err.Error(), 422)
		}
	})
}
