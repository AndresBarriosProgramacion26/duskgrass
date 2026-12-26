//go:build windows

package main

import (
	"context"
	"errors"
	"net/http"
	"os/exec"
	"syscall"
	"time"
	"unsafe"

	"field/netcheck"
	"field/yes"

	"golang.org/x/sys/windows"
)

/* "Why is the internet slow?" answered inside Duskgrass (package netcheck), with the fixes that are real ones. */

func hiddenRun(ctx context.Context, exe string, args ...string) ([]byte, error) {
	c := exec.CommandContext(ctx, exe, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	return c.Output()
}

var netReading = func(ctx context.Context) (netcheck.Reading, error) {
	ctx, stop := context.WithTimeout(ctx, 90*time.Second) // forty lost pings take forty seconds
	defer stop()
	out, err := hiddenRun(ctx, powershell(), "-NoProfile", "-NonInteractive", "-Command", netcheck.Script)
	if err != nil {
		return netcheck.Reading{}, errors.New("Windows did not say how the network is doing")
	}
	r, err := netcheck.Read(string(out))
	if err == nil && r.OnWifi {
		r.Wireless = wifiLink()
	}
	return r, err
}

// wifiLink asks Windows' Wi-Fi service about the link in use. Nil when it does not say.
func wifiLink() (w *netcheck.Wifi) {
	withWifi(func(h uintptr, a *windows.GUID) {
		var size uint32
		var now *struct { // WLAN_CONNECTION_ATTRIBUTES
			state, mode                         uint32
			profile                             [256]uint16
			ssidLen                             uint32
			ssid                                [32]byte
			kind                                uint32
			station                             [8]byte
			phy, phyIndex, signal, received, tx uint32
			locked, oneX, auth, cipher          uint32
		}
		if r, _ := call(wlanAPI.NewProc("WlanQueryInterface"), h, ptr(a), 7, 0, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&now)), 0); r != 0 || now == nil {
			return
		}
		defer call(wlanAPI.NewProc("WlanFreeMemory"), uintptr(unsafe.Pointer(now)))
		w = &netcheck.Wifi{Signal: int(now.signal), Auth: int(now.auth)}
	})
	return w
}

// restartCardScript restarts only the card the internet goes through.
const restartCardScript = `$r = Get-NetRoute -DestinationPrefix '0.0.0.0/0' | Sort-Object RouteMetric | Select-Object -First 1; $a = if ($r) { Get-NetAdapter -InterfaceIndex $r.ifIndex } else { Get-NetAdapter -Physical | Where-Object Status -ne 'Disabled' }; $a | Where-Object HardwareInterface | Restart-NetAdapter -Confirm:$false`

func restartNetPlan(*hub, string) (yes.Question, func() error, error) {
	return yes.Question{Title: "Restart the network card?", Yes: "Restart it", Done: "It was restarted", Lines: []string{
		"The connection drops for about ten seconds, and calls, games and remote control with it",
		"Windows asks for permission once"}}, func() error { return protectRun(restartCardScript) }, nil
}

func forgetLookups(*hub, string) error {
	if apart != "" {
		return errors.New("A test copy leaves Windows as it is")
	}
	ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
	defer stop()
	if _, err := hiddenRun(ctx, "ipconfig.exe", "/flushdns"); err != nil {
		return errors.New("Windows did not clear them")
	}
	return nil
}

func netcheckRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /netcheck", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		got, err := netReading(r.Context())
		var p netcheck.Report
		if err == nil {
			p = netcheck.Explain(got)
		}
		give(w, p, err)
	})
	mux.HandleFunc("GET /netcheck/reach", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		l, err := netcheck.Reach(r.Context(), r.URL.Query().Get("to"), netcheck.Ports)
		give(w, l, err)
	})
}
