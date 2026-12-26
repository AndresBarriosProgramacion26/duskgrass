//go:build windows

package main

import (
	"field/binds"

	"golang.org/x/sys/windows"
)

/* The keys that change with the program in front. What they are and when they are off is in binds; this connects it to Duskgrass's window. */

var appKeys = openKeys("me/binds.json")

func openKeys(file string) *binds.Binds {
	return binds.Open(data(file), binds.Windows{Window: func() windows.HWND { return windows.HWND(field.Load()) }}, guarded)
}

// followKeys runs on the window's own thread, which is the only one that may take keys and hand them back.
func followKeys() {
	f := windows.GetForegroundWindow()
	appKeys.Front(exeOf(f), playing() || fills(f))
}
