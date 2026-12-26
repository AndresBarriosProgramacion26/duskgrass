//go:build windows

package main

import (
	"time"
	"unsafe"

	"field/inuse"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

/* What the bar says while the camera, the microphone or the location is being used, and while there is no internet: the
   signs Windows keeps on its own taskbar, which Duskgrass's bar hides. */

type signs struct {
	Camera   []string `json:"camera"`
	Mic      []string `json:"mic"`
	Location []string `json:"location"`
	Offline  bool     `json:"offline"`
}

func signsNow() signs {
	since := time.Now().Add(-windows.DurationSinceBoot() - time.Minute)
	boot := uint64(since.UnixNano()/100) + 116444736000000000
	var flags uint32
	on, asked := call(windows.NewLazySystemDLL("wininet.dll").NewProc("InternetGetConnectedState"), uintptr(unsafe.Pointer(&flags)), 0)
	return signs{Camera: inuse.Now(uses("webcam"), boot), Mic: inuse.Now(uses("microphone"), boot), Location: inuse.Now(uses("location"), boot), Offline: asked && on == 0}
}

func uses(what string) (l []inuse.Use) {
	at := `Software\Microsoft\Windows\CurrentVersion\CapabilityAccessManager\ConsentStore\` + what
	for _, under := range []string{at, at + `\NonPackaged`} {
		k, err := registry.OpenKey(registry.CURRENT_USER, under, registry.ENUMERATE_SUB_KEYS)
		if err != nil {
			continue
		}
		names, _ := k.ReadSubKeyNames(-1)
		k.Close()
		for _, n := range names {
			one, err := registry.OpenKey(registry.CURRENT_USER, under+`\`+n, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			start, _, _ := one.GetIntegerValue("LastUsedTimeStart")
			stop, _, err := one.GetIntegerValue("LastUsedTimeStop")
			one.Close()
			if err == nil {
				l = append(l, inuse.Use{Key: n, Start: start, Stop: stop})
			}
		}
	}
	return l
}
