//go:build windows

package main

import (
	"errors"
	"fmt"
	"unsafe"

	"field/clip"
	"field/part"

	"golang.org/x/sys/windows"
)

/* The colour under the mouse pointer, copied as #RRGGBB with Win+Shift+C. It reads that one point and nothing else. */

var _ = plugIn(piece{
	Part: part.Part{ID: "colour", Name: "Pick a colour", About: "Win + Shift + C copies the colour under the pointer", Slot: part.Feature,
		Touches: &part.Touches{Uses: []string{"clipboard"}}},
})

func pickColour() error {
	if !partOn("colour") || playing() {
		return nil
	}
	gdi := windows.NewLazySystemDLL("gdi32.dll")
	var at struct{ x, y int32 }
	if ok, _ := call(user32.NewProc("GetCursorPos"), uintptr(unsafe.Pointer(&at))); ok == 0 {
		return errors.New("Windows did not say where the pointer is")
	}
	screen, _ := call(user32.NewProc("GetDC"), 0)
	defer call(user32.NewProc("ReleaseDC"), 0, screen)
	c, _ := call(gdi.NewProc("GetPixel"), screen, uintptr(at.x), uintptr(at.y))
	if uint32(c) == 0xFFFFFFFF {
		return errors.New("That point could not be read")
	}
	hex := fmt.Sprintf("#%02X%02X%02X", byte(c), byte(c>>8), byte(c>>16))
	if err := clip.Put(hex, false); err != nil {
		return err
	}
	chime(0x40, "Copied the colour "+hex)
	return nil
}
