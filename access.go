//go:build windows

package main

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

/* Seeing and hearing: what Windows already does for it, within reach from Duskgrass, and Windows' own text size, which its
   pages and bar follow. Nothing here changes a setting; Windows' own pages do that. */

// textSize is Windows' "Text size" slider, in percent from 100 to 225.
func textSize() int {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Accessibility`, registry.QUERY_VALUE)
	if err != nil {
		return 100
	}
	defer k.Close()
	n, _, err := k.GetIntegerValue("TextScaleFactor")
	if err != nil || n < 100 || n > 225 {
		return 100
	}
	return int(n)
}

// windowsProgram starts one of Windows' own programs, from its own folder and nowhere else.
func windowsProgram(name, missing string) error {
	p := filepath.Join(os.Getenv("SystemRoot"), "System32", name)
	if !exists(p) {
		return errors.New(missing)
	}
	return open(p)
}

// They are for the person, from the menu; no AI is offered them.
func seeingActions() []action {
	return []action{
		{id: "captions", do: plain(func(string) error {
			return windowsProgram("LiveCaptions.exe", "This Windows has no Live captions. Windows 11 version 22H2 or newer has them")
		})},
		{id: "magnifier", do: plain(func(string) error {
			return windowsProgram("Magnify.exe", "Windows' Magnifier is not on this PC")
		})},
		{id: "easy-access", do: plain(func(string) error {
			return open("ms-settings:easeofaccess")
		})},
	}
}
