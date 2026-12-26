//go:build windows

package main

import (
	"errors"
	"slices"
	"unsafe"

	"golang.org/x/sys/windows"
)

/* The sound outputs and the Wi-Fi networks this PC already knows, so both can be changed inside Duskgrass. A network that
   needs a password for the first time is left to Windows: Duskgrass never asks for one. */

type Output struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	On   bool   `json:"on"`
}
type Wifi struct {
	Name   string `json:"name"`
	On     bool   `json:"on"`
	Near   bool   `json:"near"`
	Signal int    `json:"signal"`
}
type Links struct {
	Sound   *Sound   `json:"sound"`
	Outputs []Output `json:"outputs"`
	Wifi    []Wifi   `json:"wifi"`
	HasWifi bool     `json:"hasWifi"`
	Range   bool     `json:"range"` // Windows let Duskgrass see which ones are in range
}

func links() Links {
	l := Links{Sound: sound(), Outputs: outputs()}
	l.Wifi, l.HasWifi, l.Range = wifi()
	return l
}

func textAt(p *uint16) string {
	if p == nil {
		return ""
	}
	s := windows.UTF16PtrToString(p)
	windows.CoTaskMemFree(unsafe.Pointer(p))
	return s
}

func (o *object) id() string {
	var p *uint16
	if !o.call(5, uintptr(unsafe.Pointer(&p))) {
		return ""
	}
	return textAt(p)
}

func outputs() []Output { return soundEnds(0) }

// soundEnds lists what plays sound (0) or hears it (1).
func soundEnds(flow uintptr) (l []Output) {
	l = []Output{}
	com(func(all *object) {
		var now, list *object
		used := ""
		if all.call(4, flow, 1, uintptr(unsafe.Pointer(&now))) && now != nil {
			used = now.id()
			now.call(2)
		}
		if !all.call(3, flow, 1, uintptr(unsafe.Pointer(&list))) || list == nil {
			return
		}
		defer list.call(2)
		var n uint32
		list.call(3, uintptr(unsafe.Pointer(&n)))
		for i := range n {
			var d, props *object
			if !list.call(4, uintptr(i), uintptr(unsafe.Pointer(&d))) || d == nil {
				continue
			}
			o := Output{ID: d.id()}
			if d.call(4, 0, uintptr(unsafe.Pointer(&props))) && props != nil {
				kind, _ := windows.GUIDFromString("{A45C254E-DF1C-4EFD-8020-67D146A850E0}")
				key := struct {
					kind windows.GUID
					n    uint32
				}{kind, 14}
				var v struct {
					vt   uint16
					_    [6]byte
					text *uint16
					_    uintptr
				}
				if props.call(5, uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&v))) && v.vt == 31 {
					o.Name = textAt(v.text)
				}
				props.call(2)
			}
			d.call(2)
			if o.On = o.ID == used; o.ID != "" && o.Name != "" {
				l = append(l, o)
			}
		}
	})
	return l
}

func setOutput(id string) error {
	if !slices.ContainsFunc(outputs(), func(o Output) bool { return o.ID == id }) {
		return errors.New("That output is not connected any more")
	}
	return useSoundEnd(id)
}

func useSoundEnd(id string) error {
	done := false
	com(func(*object) {
		maker, _ := windows.GUIDFromString("{870AF99C-171D-4F9E-AF0D-E63DF40C2BC9}")
		kind, _ := windows.GUIDFromString("{F8679F50-850A-41CF-9C72-430F290290C8}")
		var p *object
		r, ok := call(windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance"), uintptr(unsafe.Pointer(&maker)), 0, 23, uintptr(unsafe.Pointer(&kind)), uintptr(unsafe.Pointer(&p)))
		if !ok || int32(r) < 0 || p == nil {
			return
		}
		defer p.call(2)
		done = true
		for role := range uintptr(3) { // for programs, for music and for calls
			done = p.call(13, uintptr(unsafe.Pointer(u16(id))), role) && done
		}
	})
	if !done {
		return errors.New("Windows did not change it")
	}
	return nil
}

var wlanAPI = windows.NewLazySystemDLL("wlanapi.dll")

// withWifi opens Windows' Wi-Fi service for the first adapter.
func withWifi(f func(h uintptr, adapter *windows.GUID)) bool {
	if wlanAPI.Load() != nil {
		return false
	}
	var version uint32
	var h uintptr
	if r, _ := call(wlanAPI.NewProc("WlanOpenHandle"), 2, 0, uintptr(unsafe.Pointer(&version)), uintptr(unsafe.Pointer(&h))); r != 0 {
		return false
	}
	defer call(wlanAPI.NewProc("WlanCloseHandle"), h, 0)
	var list *struct {
		n, _  uint32
		first windows.GUID
	}
	if r, _ := call(wlanAPI.NewProc("WlanEnumInterfaces"), h, 0, uintptr(unsafe.Pointer(&list))); r != 0 || list == nil {
		return false
	}
	defer call(wlanAPI.NewProc("WlanFreeMemory"), uintptr(unsafe.Pointer(list)))
	if list.n == 0 {
		return false
	}
	f(h, &list.first)
	return true
}

func wifi() (l []Wifi, has, seen bool) {
	l = []Wifi{}
	has = withWifi(func(h uintptr, a *windows.GUID) {
		type profile struct {
			name  [256]uint16
			flags uint32
		}
		var saved *struct {
			n, _  uint32
			first profile
		}
		if r, _ := call(wlanAPI.NewProc("WlanGetProfileList"), h, ptr(a), 0, uintptr(unsafe.Pointer(&saved))); r != 0 || saved == nil {
			return
		}
		for _, p := range unsafe.Slice(&saved.first, saved.n) {
			l = append(l, Wifi{Name: windows.UTF16ToString(p.name[:])})
		}
		call(wlanAPI.NewProc("WlanFreeMemory"), uintptr(unsafe.Pointer(saved)))
		find := func(name string) *Wifi {
			if i := slices.IndexFunc(l, func(w Wifi) bool { return w.Name == name }); i >= 0 {
				return &l[i]
			}
			return &Wifi{}
		}
		type network struct {
			profile [256]uint16
			_       [23]uint32 // name, kind and radio
			signal  uint32
			_       [5]uint32
		}
		var near *struct {
			n, _  uint32
			first network
		}
		if r, _ := call(wlanAPI.NewProc("WlanGetAvailableNetworkList"), h, ptr(a), 0, 0, uintptr(unsafe.Pointer(&near))); r == 0 && near != nil {
			seen = true
			for _, n := range unsafe.Slice(&near.first, near.n) {
				w := find(windows.UTF16ToString(n.profile[:]))
				w.Near, w.Signal = true, max(w.Signal, int(n.signal))
			}
			call(wlanAPI.NewProc("WlanFreeMemory"), uintptr(unsafe.Pointer(near)))
		}
		var size uint32
		var now *struct {
			state, mode uint32
			profile     [256]uint16
		}
		if r, _ := call(wlanAPI.NewProc("WlanQueryInterface"), h, ptr(a), 7, 0, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&now)), 0); r == 0 && now != nil {
			if w := find(windows.UTF16ToString(now.profile[:])); now.state == 1 {
				w.On, w.Near = true, true
			}
			call(wlanAPI.NewProc("WlanFreeMemory"), uintptr(unsafe.Pointer(now)))
		}
	})
	return l, has, seen
}

func joinWifi(name string) error {
	l, _, _ := wifi()
	if !slices.ContainsFunc(l, func(w Wifi) bool { return w.Name == name }) {
		return errUnknown
	}
	bad := true
	withWifi(func(h uintptr, a *windows.GUID) {
		p := struct {
			mode          uint32
			profile       *uint16
			name, station uintptr
			kind, flags   uint32
		}{profile: u16(name), kind: 1}
		r, _ := call(wlanAPI.NewProc("WlanConnect"), h, ptr(a), uintptr(unsafe.Pointer(&p)), 0)
		bad = r != 0
	})
	if bad {
		return errors.New("Windows could not join it. It may be out of range")
	}
	return nil
}
