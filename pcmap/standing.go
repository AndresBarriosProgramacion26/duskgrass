//go:build windows

package pcmap

import (
	"slices"

	"golang.org/x/sys/windows"

	"field/changes"
)

var pkDriver = propKey{windows.GUID{Data1: 0xa8b865dd, Data2: 0x2e3d, Data3: 0x4094, Data4: [8]byte{0xad, 0x97, 0xe5, 0x93, 0xa7, 0x0c, 0x75, 0xd6}}, 3}

// Standing is how the PC is set up: the settings and devices on the map, what starts with Windows, and the drivers that
// an update is felt in. Nothing in it says what the person has been doing. With kinds named, only those are read.
func Standing(only ...string) (out []changes.Item) {
	want := func(k string) bool { return len(only) == 0 || slices.Contains(only, k) }
	if want("Setting") {
		for _, s := range settings() {
			key := s.Group + "/" + s.ID
			out = append(out, changes.Item{Kind: "Setting", Key: key, Name: s.Name, Value: s.Value, Back: stored(key), Open: s.URI})
		}
	}
	if want("Device") {
		devs, _ := devices()
		for _, d := range devs {
			v := "connected"
			switch {
			case d.Problem:
				v = "has a problem"
			case d.Disabled:
				v = "switched off"
			case d.Off:
				v = "not connected"
			}
			out = append(out, changes.Item{Kind: "Device", Key: d.ID, Name: d.Name, Value: v})
		}
	}
	if want("Starts with Windows") {
		for _, s := range startup() {
			v := "off"
			if s.On {
				v = "on"
			}
			out = append(out, changes.Item{Kind: "Starts with Windows", Key: s.Name, Name: s.Name, Value: v})
		}
	}
	if want("Driver") || want("Graphics driver") {
		out = append(out, drivers()...)
	}
	return out
}

func drivers() (out []changes.Item) {
	set, err := windows.SetupDiGetClassDevsEx(nil, "", 0, windows.DIGCF_PRESENT|windows.DIGCF_ALLCLASSES, 0, "")
	if err != nil {
		return
	}
	defer set.Close()
	for i := 0; ; i++ {
		d, err := set.EnumDeviceInfo(i)
		if err != nil {
			return
		}
		class, _ := set.DeviceRegistryProperty(d, windows.SPDRP_CLASS)
		kind := "Driver"
		switch class {
		case "Display":
			kind = "Graphics driver"
		case "Net", "MEDIA", "Bluetooth": // the ones an update is felt in
		default:
			continue
		}
		n, _ := set.DeviceRegistryProperty(d, windows.SPDRP_DEVICEDESC)
		name, _ := n.(string)
		id, _ := set.DeviceInstanceID(d)
		if version := utf16Bytes(devProp(set, d, &pkDriver)); name != "" && version != "" {
			out = append(out, changes.Item{Kind: kind, Key: id, Name: name, Value: version})
		}
	}
}

// Hardware is the PC's parts by model name and count, for a bug report the person asked to have them in. No name of the
// PC or of anything on it.
func Hardware() (cpu string, graphics []string, memoryGB, screens int) {
	_, graphics = devices()
	return machine().CPU, graphics, int((memory().Total + 1<<29) >> 30), len(displays())
}
