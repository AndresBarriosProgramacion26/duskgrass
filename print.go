//go:build windows

package main

/* Printing to a chosen printer, with the programs Windows already has for it. */

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unsafe"

	"field/yes"

	"golang.org/x/sys/windows"
)

var winspool = windows.NewLazySystemDLL("winspool.drv")

// printers lists the printers Windows knows, and which is the usual one.
func printers() (l []string, usual string) {
	l = []string{}
	type info4 struct {
		name, server *uint16
		attributes   uint32
	}
	enum := winspool.NewProc("EnumPrintersW")
	const local, connected = 2, 4
	var need, count uint32
	enum.Call(local|connected, 0, 4, 0, 0, uintptr(unsafe.Pointer(&need)), uintptr(unsafe.Pointer(&count)))
	if need == 0 {
		return l, ""
	}
	buf := make([]uint64, need/8+1) // words, so that the pointers in it sit where they should
	if ok, _, _ := enum.Call(local|connected, 0, 4, uintptr(unsafe.Pointer(&buf[0])), uintptr(need), uintptr(unsafe.Pointer(&need)), uintptr(unsafe.Pointer(&count))); ok == 0 {
		return l, ""
	}
	for _, p := range unsafe.Slice((*info4)(unsafe.Pointer(&buf[0])), count) {
		l = append(l, windows.UTF16PtrToString(p.name))
	}
	slices.Sort(l)
	name := make([]uint16, 512)
	size := uint32(len(name))
	if ok, _, _ := winspool.NewProc("GetDefaultPrinterW").Call(uintptr(unsafe.Pointer(&name[0])), uintptr(unsafe.Pointer(&size))); ok != 0 {
		usual = windows.UTF16ToString(name)
	}
	return l, usual
}

func printPlan(h *hub, printer string) (yes.Question, func() error, error) {
	paths, text := picked()
	what, lines, err := wordsFor(paths, text)
	if err != nil {
		return yes.Question{}, nil, err
	}
	if l, _ := printers(); !slices.Contains(l, printer) || strings.Contains(printer, `"`) {
		return yes.Question{}, nil, errors.New("Windows no longer lists that printer")
	}
	q := yes.Question{Title: "Print " + what + " on " + printer + "?", Yes: "Print", Lines: lines}
	return q, func() error {
		if apart != "" {
			return errTest
		}
		said(h, "Giving "+what+" to "+printer)
		go func() {
			var err error
			if text != "" {
				err = printText(text, printer)
			}
			for _, p := range paths {
				if err = printFile(p, printer); err != nil {
					err = errors.New(filepath.Base(p) + ": " + err.Error())
					break
				}
			}
			if err != nil {
				said(h, "Not printed. "+err.Error())
				return
			}
			said(h, "Gave "+what+" to "+printer)
		}()
		return nil
	}, nil
}

func printText(text, printer string) error {
	f, err := os.CreateTemp("", "duskgrass-*.txt")
	if err != nil {
		return errors.New("The text could not be set down to print")
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString("\uFEFF" + text)
	f.Close()
	if err != nil {
		return errors.New("The text could not be set down to print")
	}
	return printFile(f.Name(), printer)
}

// printFile uses Notepad for plain text, Windows' photo printing for pictures, and for the rest whatever program says
// it can print that kind to a named printer.
func printFile(path, printer string) error {
	sys := filepath.Join(os.Getenv("SystemRoot"), "System32")
	ctx, end := context.WithTimeout(context.Background(), 2*time.Minute)
	defer end()
	var c *exec.Cmd
	switch strings.ToLower(filepath.Ext(path)) {
	case ".txt", ".md", ".log", ".csv", ".ini", ".json", ".yaml", ".yml":
		c = exec.CommandContext(ctx, filepath.Join(sys, "notepad.exe"), "/pt", path, printer)
	case ".jpg", ".jpeg", ".png", ".bmp", ".gif", ".tif", ".tiff":
		c = exec.CommandContext(ctx, filepath.Join(sys, "rundll32.exe"), filepath.Join(sys, "shimgvw.dll")+",ImageView_PrintTo", "/pt", path, printer)
	default:
		if windows.ShellExecute(0, u16("printto"), u16(path), u16(`"`+printer+`"`), nil, windows.SW_HIDE) != nil {
			return errors.New("No program here can print this kind to a chosen printer. Open it and print from there")
		}
		return nil
	}
	if c.Run() != nil {
		return errors.New("Windows' printing did not finish")
	}
	return nil
}
