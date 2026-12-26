//go:build windows

package main

import (
	"encoding/binary"
	"errors"
	"slices"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

/* Taking out a USB drive or memory card safely, in place of the icon Windows keeps beside the clock. Windows is asked to
   let go of the device; it says no while a program has something on it open, and then nothing is changed. */

const (
	ioDeviceNumber = 0x2D1080 // IOCTL_STORAGE_GET_DEVICE_NUMBER
	ioProperty     = 0x2D1400 // IOCTL_STORAGE_QUERY_PROPERTY
	busUSB, busSD  = 7, 12
	busMMC         = 13
)

func volume(letter string) (windows.Handle, error) {
	return windows.CreateFile(u16(`\\.\`+letter+":"), 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
}

// onCable says whether a drive is on a connection that things are pulled out of.
func onCable(letter string) bool {
	h, err := volume(letter)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var ask [12]byte // the device's own properties
	var out [64]byte
	var n uint32
	if windows.DeviceIoControl(h, ioProperty, &ask[0], uint32(len(ask)), &out[0], uint32(len(out)), &n, nil) != nil || n < 32 {
		return false
	}
	bus := binary.LittleEndian.Uint32(out[28:])
	return bus == busUSB || bus == busSD || bus == busMMC
}

// windowsDrive is the letter Windows itself runs from, which is never offered.
func windowsDrive() string {
	d, err := windows.GetSystemWindowsDirectory()
	if err != nil || len(d) < 1 {
		return "C"
	}
	return d[:1]
}

func removable(ds []Drive) (l []spot) {
	for _, d := range ds {
		if d.cloud || strings.EqualFold(d.Letter, windowsDrive()) || !onCable(d.Letter) {
			continue
		}
		name := d.Label
		if name == "" {
			name = "drive"
		}
		l = append(l, spot{Name: name + " " + d.Letter + ":", Path: d.Letter + `:\`})
	}
	return l
}

type deviceNumber struct{ kind, device, partition uint32 }

func numberOf(h windows.Handle) (d deviceNumber, err error) {
	var n uint32
	err = windows.DeviceIoControl(h, ioDeviceNumber, nil, 0, (*byte)(unsafe.Pointer(&d)), uint32(unsafe.Sizeof(d)), &n, nil)
	return d, err
}

// eject takes a path such as E:\ and nothing else.
func eject(path string) error {
	ds := drives()
	if !slices.ContainsFunc(removable(ds), func(s spot) bool { return strings.EqualFold(s.Path, path) }) {
		return errors.New("That drive is not one that can be taken out")
	}
	letter := path[:1]
	failed := errors.New("Windows could not let go of " + letter + ":. Close what is using it and try again")
	v, err := volume(letter)
	if err != nil {
		return failed
	}
	want, err := numberOf(v)
	windows.CloseHandle(v) // it must not be held when Windows is asked
	if err != nil {
		return failed
	}
	disks := windows.GUID{Data1: 0x53F56307, Data2: 0xB6BF, Data3: 0x11D0, Data4: [8]byte{0x94, 0xF2, 0x00, 0xA0, 0xC9, 0x1E, 0xFB, 0x8B}}
	set, err := windows.SetupDiGetClassDevsEx(&disks, "", 0, windows.DIGCF_PRESENT|windows.DIGCF_DEVICEINTERFACE, 0, "")
	if err != nil {
		return failed
	}
	defer set.Close()
	cfg := windows.NewLazySystemDLL("cfgmgr32.dll")
	for i := 0; ; i++ {
		info, err := set.EnumDeviceInfo(i)
		if err != nil {
			return failed
		}
		id, err := set.DeviceInstanceID(info)
		if err != nil {
			continue
		}
		paths, err := windows.CM_Get_Device_Interface_List(id, &disks, windows.CM_GET_DEVICE_INTERFACE_LIST_PRESENT)
		if err != nil || len(paths) == 0 {
			continue
		}
		h, err := windows.CreateFile(u16(paths[0]), 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
		if err != nil {
			continue
		}
		got, err := numberOf(h)
		windows.CloseHandle(h)
		if err != nil || got.kind != want.kind || got.device != want.device {
			continue
		}
		// the disk's parent is the device that was plugged in
		var parent uint32
		if r, ok := call(cfg.NewProc("CM_Get_Parent"), uintptr(unsafe.Pointer(&parent)), uintptr(info.DevInst), 0); !ok || r != 0 {
			return failed
		}
		var veto uint32
		var by [260]uint16
		r, ok := call(cfg.NewProc("CM_Request_Device_EjectW"), uintptr(parent), uintptr(unsafe.Pointer(&veto)), uintptr(unsafe.Pointer(&by[0])), uintptr(len(by)), 0)
		if ok && r == 0 && veto == 0 {
			return nil
		}
		return errors.New(letter + ": is still in use. Close the programs that have files on it and try again")
	}
}
