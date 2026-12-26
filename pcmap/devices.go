//go:build windows

package pcmap

import (
	"sort"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Device is one physical thing plugged in or paired, however many entries Windows makes for it.
type Device struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Bus     string   `json:"bus"`
	Parts   []string `json:"parts"`
	Problem bool     `json:"problem,omitempty"`
	Off     bool     `json:"off,omitempty"`
	// Disabled says it was switched off in Windows, which is a choice and not a fault.
	Disabled bool   `json:"disabled,omitempty"`
	Detail   string `json:"detail,omitempty"`
}

type propKey struct {
	fmt windows.GUID
	pid uint32
}

var (
	pkContainer = propKey{guid("{8c7ed206-3f8a-4827-b3ab-ae9e1faefc6c}"), 2}
	pkBusDesc   = propKey{guid("{540b947e-8b40-45bc-a8a2-6a0b894cbda2}"), 4}
	pkProblem   = propKey{guid("{4340a6c5-93fa-4706-972c-7b648008a5a7}"), 3}
	pkConnected = propKey{guid("{83da6326-97a6-4088-9453-a1923f573b29}"), 15}
)

func devProp(set windows.DevInfo, d *windows.DevInfoData, k *propKey) []byte {
	var typ, n uint32
	b := make([]byte, 1024)
	r, ok := call(setupapi.NewProc("SetupDiGetDevicePropertyW"), uintptr(set), ptr(d), ptr(k), ptr(&typ), ptr(&b[0]), 1024, ptr(&n), 0)
	if !ok || r == 0 || n > 1024 {
		return nil
	}
	return b[:n]
}
func utf16Bytes(b []byte) string {
	if len(b) < 2 {
		return ""
	}
	return strings.TrimSpace(windows.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&b[0])), len(b)/2)))
}

func edid(id string) (name string) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Enum\`+id+`\Device Parameters`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	b, _, err := k.GetBinaryValue("EDID")
	if err != nil {
		return ""
	}
	for o := 54; o+18 <= len(b) && o < 126; o += 18 {
		if b[o] == 0 && b[o+1] == 0 && b[o+3] == 0xFC {
			name = strings.TrimSpace(strings.SplitN(string(b[o+5:o+18]), "\n", 2)[0])
		}
	}
	return
}

func devices() (out []Device, gpus []string) {
	set, err := windows.SetupDiGetClassDevsEx(nil, "", 0, windows.DIGCF_PRESENT|windows.DIGCF_ALLCLASSES, 0, "")
	if err != nil {
		return
	}
	defer set.Close()
	type box struct {
		Device
		classes map[string]string
		best    int
	}
	m := map[string]*box{}
	for i := 0; ; i++ {
		d, err := set.EnumDeviceInfo(i)
		if err != nil {
			break
		}
		if v, _ := set.DeviceRegistryProperty(d, windows.SPDRP_CLASS); v == "Display" {
			n, _ := set.DeviceRegistryProperty(d, windows.SPDRP_DEVICEDESC)
			if s, _ := n.(string); s != "" {
				gpus = append(gpus, s)
			}
		}
		cb := devProp(set, d, &pkContainer)
		if len(cb) != 16 {
			continue
		}
		c := (*windows.GUID)(unsafe.Pointer(&cb[0])).String()
		if c == "{00000000-0000-0000-FFFF-FFFFFFFFFFFF}" || c == "{00000000-0000-0000-0000-000000000000}" {
			continue // the PC itself
		}
		id, _ := set.DeviceInstanceID(d)
		str := func(p windows.SPDRP) string {
			v, _ := set.DeviceRegistryProperty(d, p)
			s, _ := v.(string)
			return strings.TrimSpace(s)
		}
		class, friendly := str(windows.SPDRP_CLASS), str(windows.SPDRP_FRIENDLYNAME)
		if friendly == "" {
			friendly = str(windows.SPDRP_DEVICEDESC)
		}
		x := m[c]
		if x == nil {
			x = &box{classes: map[string]string{}}
			x.ID = c
			m[c] = x
		}
		if _, ok := x.classes[class]; !ok || class == "AudioEndpoint" {
			x.classes[class] = friendly
		}
		if p := devProp(set, d, &pkProblem); len(p) == 4 {
			switch at[uint32](p, 0) {
			case 0, 45: // working, or not plugged in
			case 22: // CM_PROB_DISABLED
				x.Disabled = true
			default:
				x.Problem = true
			}
		}
		if p := devProp(set, d, &pkConnected); len(p) > 0 && p[0] == 0 {
			x.Off = true
		}
		enum, _, _ := strings.Cut(id, `\`)
		switch enum {
		case "USB", "USBSTOR":
			x.Bus = "USB"
		case "BTHENUM", "BTHLE", "BTHLEDEVICE":
			x.Bus = "Bluetooth"
		case "DISPLAY":
			x.Bus = "Display"
		}
		name, score := friendly, 1
		if s := utf16Bytes(devProp(set, d, &pkBusDesc)); s != "" && enum == "USB" {
			name, score = s, 4
		}
		switch class {
		case "Monitor":
			if s := edid(id); s != "" {
				name = s
			}
			score = 6
		case "Camera", "Image", "DiskDrive", "Bluetooth":
			score = 5
		}
		if score > x.best && name != "" {
			x.best, x.Name = score, name
		}
	}
	for _, x := range m {
		hub := true
		for c, n := range x.classes {
			if c != "USB" && c != "" || c == "USB" && !strings.Contains(strings.ToLower(n), "hub") {
				hub = false
			}
		}
		if hub || x.Name == "" {
			continue
		}
		low := strings.ToLower(x.Name)
		has := func(c string) bool { _, ok := x.classes[c]; return ok }
		switch {
		case has("Monitor"):
			x.Kind = "display"
		case has("Camera") || has("Image"):
			x.Kind = "camera"
		case has("DiskDrive"):
			x.Kind = "storage"
		case has("AudioEndpoint") || has("MEDIA"):
			x.Kind = "audio"
		case strings.Contains(low, "keyboard"):
			x.Kind = "keyboard"
		case strings.Contains(low, "mouse"):
			x.Kind = "mouse"
		case has("Mouse"):
			x.Kind = "mouse"
		case has("Keyboard"):
			x.Kind = "keyboard"
		case has("Printer") || has("PrintQueue"):
			x.Kind = "printer"
		default:
			x.Kind = "other"
		}
		for c, n := range x.classes {
			if c != "" && c != "USB" {
				x.Parts = append(x.Parts, c+": "+n)
			}
		}
		sort.Strings(x.Parts)
		if x.Bus == "" {
			x.Bus = "Built in"
		}
		out = append(out, x.Device)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Kind+out[i].Name < out[j].Kind+out[j].Name })
	return
}

// Display is an active screen mode.
type Display struct {
	GPU   string `json:"gpu"`
	W     uint32 `json:"w"`
	H     uint32 `json:"h"`
	Hz    uint32 `json:"hz"`
	Bits  uint32 `json:"bits"`
	Main  bool   `json:"main"`
	Scale uint32 `json:"scale,omitempty"`
}

func displays() (out []Display) {
	for i := uintptr(0); i < 16; i++ {
		dd := make([]byte, 840)
		*(*uint32)(unsafe.Pointer(&dd[0])) = 840
		if r, _ := call(user32.NewProc("EnumDisplayDevicesW"), 0, i, ptr(&dd[0]), 0); r == 0 {
			break
		}
		flags := at[uint32](dd, 324)
		if flags&1 == 0 {
			continue
		}
		dm := make([]byte, 220)
		*(*uint16)(unsafe.Pointer(&dm[68])) = 220
		if r, _ := call(user32.NewProc("EnumDisplaySettingsW"), ptr(&dd[4]), 0xFFFFFFFF, ptr(&dm[0])); r == 0 {
			continue
		}
		out = append(out, Display{utf16Bytes(dd[68:324]), at[uint32](dm, 172), at[uint32](dm, 176), at[uint32](dm, 184), at[uint32](dm, 168), flags&4 != 0, 0})
	}
	return
}

/* ---------- sound ---------- */

type Audio struct {
	Out    string   `json:"out"`
	In     string   `json:"in"`
	Volume float64  `json:"volume"`
	Mute   bool     `json:"mute"`
	Peak   float64  `json:"peak"`
	Play   []string `json:"play"`   // programs playing sound now
	Listen []string `json:"listen"` // programs using the microphone now
}

type audioCollector struct{ enum comObj }

func newAudio() *audioCollector {
	a := &audioCollector{}
	clsid, iid := guid("{BCDE0395-E52F-467C-8E3D-C4579291692E}"), guid("{A95664D2-9614-4F35-A746-DE8DB63617E6}")
	if r, ok := call(ole32.NewProc("CoCreateInstance"), ptr(&clsid), 0, 23, ptr(&iid), ptr(&a.enum)); !ok || r != 0 {
		a.enum = 0
	}
	return a
}

var (
	iidSessions = guid("{77AA99A0-1BD6-484F-8BC7-2C654C9A9B6F}")
	iidControl2 = guid("{bfb7ff88-7239-4fc9-8fa2-07c950be9c6d}")
	iidMeter    = guid("{C02216F6-8C67-4B5B-9D00-D008E73E0064}")
	iidVolume   = guid("{5CDF2C82-841E-4546-9722-0CF74078229A}")
	pkFriendly  = propKey{guid("{a45c254e-df1c-4efd-8020-67d146a850e0}"), 14}
)

func (a *audioCollector) side(flow uintptr, owner map[uint32]string, vol *Audio) (name string, active []string) {
	active = []string{}
	var dev comObj
	if a.enum == 0 || a.enum.call(4, flow, 0, ptr(&dev)) != 0 || dev == 0 {
		return
	}
	defer dev.release()
	var store comObj
	if dev.call(4, 0, ptr(&store)) == 0 {
		var pv [3]uintptr
		if store.call(5, ptr(&pkFriendly), ptr(&pv[0])) == 0 {
			if uint16(pv[0]) == 31 && pv[1] != 0 {
				name = windows.UTF16PtrToString(*(**uint16)(unsafe.Pointer(&pv[1])))
			}
			call(ole32.NewProc("PropVariantClear"), ptr(&pv[0]))
		}
		store.release()
	}
	if vol != nil {
		var m, v comObj
		if dev.call(3, ptr(&iidMeter), 23, 0, ptr(&m)) == 0 {
			var f float32
			m.call(3, ptr(&f))
			vol.Peak = float64(f)
			m.release()
		}
		if dev.call(3, ptr(&iidVolume), 23, 0, ptr(&v)) == 0 {
			var f float32
			var mute int32
			v.call(9, ptr(&f))
			v.call(15, ptr(&mute))
			vol.Volume, vol.Mute = float64(f), mute != 0
			v.release()
		}
	}
	var mgr, list comObj
	if dev.call(3, ptr(&iidSessions), 23, 0, ptr(&mgr)) != 0 {
		return
	}
	defer mgr.release()
	if mgr.call(5, ptr(&list)) != 0 {
		return
	}
	defer list.release()
	var n int32
	list.call(3, ptr(&n))
	seen := map[string]bool{}
	for i := uintptr(0); i < uintptr(n); i++ {
		var s comObj
		if list.call(4, i, ptr(&s)) != 0 {
			continue
		}
		if c := s.query(&iidControl2); c != 0 {
			var st int32
			var pid uint32
			c.call(3, ptr(&st))
			c.call(14, ptr(&pid))
			// Playing counts only when it can be heard; recorders of the PC's own sound also hold a session.
			heard := flow == 1
			if m := s.query(&iidMeter); m != 0 {
				var f float32
				m.call(3, ptr(&f))
				heard = heard || f > 1e-4
				m.release()
			}
			if id := owner[pid]; st == 1 && heard && id != "" && !seen[id] {
				seen[id] = true
				active = append(active, id)
			}
			c.release()
		}
		s.release()
	}
	sort.Strings(active)
	return
}

func (a *audioCollector) read(owner map[uint32]string) Audio {
	var o Audio
	o.Out, o.Play = a.side(0, owner, &o)
	o.In, o.Listen = a.side(1, owner, nil)
	return o
}
