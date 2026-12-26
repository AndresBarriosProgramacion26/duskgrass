//go:build windows

package pcmap

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

/* ---------- settings ---------- */

// Setting is one Windows choice: what it is set to, what it affects, and where to change it.
type Setting struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Value string   `json:"value"`
	Group string   `json:"group"`
	URI   string   `json:"uri,omitempty"`
	Links []string `json:"links"` // hardware, peripheral kinds or app:<id>
}

func onOff(v, on uint64) string {
	if v == on {
		return "On"
	}
	return "Off"
}

func settings() (out []Setting) {
	add := func(group, name, value, uri string, links ...string) {
		if value != "" {
			out = append(out, Setting{strings.ToLower(strings.ReplaceAll(name, " ", "-")), name, value, group, uri, links})
		}
	}
	cu, lm := registry.CURRENT_USER, registry.LOCAL_MACHINE
	// flag shows a registry switch; when Windows stores nothing, def says what that means.
	flag := func(k registry.Key, path, name string, on uint64, def string) string {
		if v, ok := regInt(k, path, name); ok {
			return onOff(v, on)
		}
		return def
	}

	acValue := func(sub, set string) (uint64, bool) { return 0, false }
	var scheme *windows.GUID
	if r, ok := call(powrprof.NewProc("PowerGetActiveScheme"), 0, ptr(&scheme)); ok && r == 0 && scheme != nil {
		defer windows.LocalFree(windows.Handle(uintptr(unsafe.Pointer(scheme))))
		b := make([]byte, 512)
		n := uint32(512)
		call(powrprof.NewProc("PowerReadFriendlyName"), 0, ptr(scheme), 0, 0, ptr(&b[0]), ptr(&n))
		add("Performance", "Power plan", utf16Bytes(b), "ms-settings:powersleep", "cpu", "gpu")
		read := powrprof.NewProc("PowerReadACValueIndex")
		acValue = func(sub, set string) (uint64, bool) {
			a, b := guid(sub), guid(set)
			var v uint32
			r, ok := call(read, 0, ptr(scheme), ptr(&a), ptr(&b), ptr(&v))
			return uint64(v), ok && r == 0
		}
		if v, ok := acValue("{2a737441-1930-4402-8d77-b2bebba308a3}", "{48e6b7a6-50f5-4782-a5d4-53bb8f07e226}"); ok {
			add("Performance", "USB power saving", onOff(v, 1), "", "usb")
		}
	}
	moreSettings(add, acValue)
	add("Performance", "Game Mode", flag(cu, `Software\Microsoft\GameBar`, "AutoGameModeEnabled", 1, "On"), "ms-settings:gaming-gamemode", "cpu", "gpu")
	add("Performance", "GPU scheduling", flag(lm, `SYSTEM\CurrentControlSet\Control\GraphicsDrivers`, "HwSchMode", 2, ""), "ms-settings:display-advancedgraphics", "gpu")
	gfx := regStr(cu, `Software\Microsoft\DirectX\UserGpuPreferences`, "DirectXUserGlobalSettings")
	for key, name := range map[string]string{"SwapEffectUpgradeEnable": "Windowed game boost", "VRROptimizeEnable": "Variable refresh rate"} {
		if _, rest, ok := strings.Cut(gfx, key+"="); ok {
			add("Performance", name, onOff(uint64(rest[0]), '1'), "ms-settings:display-advancedgraphics", "gpu", "display")
		}
	}
	add("Performance", "Game recording", flag(cu, `System\GameConfigStore`, "GameDVR_Enabled", 1, ""), "ms-settings:gaming-gamedvr", "gpu")
	add("Security", "Memory integrity", flag(lm, `SYSTEM\CurrentControlSet\Control\DeviceGuard\Scenarios\HypervisorEnforcedCodeIntegrity`, "Enabled", 1, ""), "ms-settings:windowsdefender", "cpu", "memory")
	add("Security", "Secure Boot", flag(lm, `SYSTEM\CurrentControlSet\Control\SecureBoot\State`, "UEFISecureBootEnabled", 1, ""), "", "board")

	const pers = `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`
	mode := "Dark"
	if v, ok := regInt(cu, pers, "AppsUseLightTheme"); ok && v == 1 {
		mode = "Light"
	}
	add("Look", "App colours", mode, "ms-settings:colors", "app:explorer")
	add("Look", "Transparency", flag(cu, pers, "EnableTransparency", 1, ""), "ms-settings:colors", "app:dwm")
	if v, ok := regInt(cu, `Software\Microsoft\Windows\DWM`, "AccentColor"); ok {
		h := func(x uint64) string { s := strconv.FormatUint(x&255, 16); return strings.Repeat("0", 2-len(s)) + s }
		add("Look", "Accent colour", "#"+h(v)+h(v>>8)+h(v>>16), "ms-settings:colors", "app:dwm")
	}
	add("Look", "Still wallpaper", filepath.Base(regStr(cu, `Control Panel\Desktop`, "WallPaper")), "ms-settings:personalization-background", "display")

	accel := "On"
	if regStr(cu, `Control Panel\Mouse`, "MouseSpeed") == "0" {
		accel = "Off"
	}
	add("Controls", "Mouse acceleration", accel, "ms-settings:mousetouchpad", "mouse")
	add("Controls", "Pointer speed", regStr(cu, `Control Panel\Mouse`, "MouseSensitivity")+" of 20", "ms-settings:mousetouchpad", "mouse")
	add("Controls", "Key repeat rate", regStr(cu, `Control Panel\Keyboard`, "KeyboardSpeed")+" of 31", "ms-settings:keyboard", "keyboard")
	add("Privacy", "Advertising ID", flag(cu, `Software\Microsoft\Windows\CurrentVersion\AdvertisingInfo`, "Enabled", 1, ""), "ms-settings:privacy-general")
	for id, d := range map[string][2]string{"microphone": {"Microphone access", "audio"}, "webcam": {"Camera access", "camera"}} {
		v := regStr(cu, `Software\Microsoft\Windows\CurrentVersion\CapabilityAccessManager\ConsentStore\`+id, "Value")
		if v != "" {
			add("Privacy", d[0], map[bool]string{true: "On", false: "Off"}[v == "Allow"], "ms-settings:privacy-"+id, d[1])
		}
	}
	if v := regStr(cu, "Environment", "OLLAMA_CONTEXT_LENGTH"); v != "" {
		add("AI", "Ollama context", v+" tokens", "", "app:ollama")
	}
	if v := regStr(cu, "Environment", "OLLAMA_KEEP_ALIVE"); v != "" {
		add("AI", "Ollama keeps models", v, "", "app:ollama", "gpu")
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Group+out[i].Name < out[j].Group+out[j].Name })
	return
}

/* ---------- startup and services ---------- */

type Startup struct {
	Name string `json:"name"`
	On   bool   `json:"on"`
	App  string `json:"app,omitempty"`
}

var exeRe = regexp.MustCompile(`(?i)([^\\/"]+)\.exe`)

func startup() (out []Startup) {
	const cv = `Software\Microsoft\Windows\CurrentVersion\`
	// Windows keeps the on/off choice apart from the entry: an odd first byte means switched off.
	enabled := func(k registry.Key, list, name string) bool {
		h, err := registry.OpenKey(k, cv+`Explorer\StartupApproved\`+list, registry.QUERY_VALUE)
		if err != nil {
			return true
		}
		defer h.Close()
		b, _, err := h.GetBinaryValue(name)
		return err != nil || len(b) == 0 || b[0]&1 == 0
	}
	run := func(k registry.Key, path, list string) {
		h, err := registry.OpenKey(k, path, registry.QUERY_VALUE)
		if err != nil {
			return
		}
		defer h.Close()
		names, _ := h.ReadValueNames(-1)
		for _, n := range names {
			if n == "" {
				continue
			}
			s := Startup{Name: n, On: enabled(k, list, n)}
			// Only the program name leaves this function: command lines can hold secrets.
			if v, _, err := h.GetStringValue(n); err == nil {
				if m := exeRe.FindStringSubmatch(v); m != nil {
					s.App = strings.ToLower(m[1])
				}
			}
			out = append(out, s)
		}
	}
	run(registry.CURRENT_USER, cv+"Run", "Run")
	run(registry.LOCAL_MACHINE, cv+"Run", "Run")
	run(registry.LOCAL_MACHINE, `Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Run`, "Run32")
	for _, d := range []struct {
		k   registry.Key
		dir string
	}{{registry.CURRENT_USER, os.Getenv("APPDATA")}, {registry.LOCAL_MACHINE, os.Getenv("ProgramData")}} {
		es, _ := os.ReadDir(filepath.Join(d.dir, `Microsoft\Windows\Start Menu\Programs\Startup`))
		for _, e := range es {
			if e.Name() == "desktop.ini" {
				continue
			}
			n := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
			out = append(out, Startup{n, enabled(d.k, "StartupFolder", e.Name()), strings.ToLower(strings.ReplaceAll(n, " ", ""))})
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return
}

type Service struct {
	Name string `json:"name"`
	App  string `json:"app"`
	Pid  uint32 `json:"pid"`
}

func services(owner map[uint32]string) (out []Service) {
	h, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_ENUMERATE_SERVICE)
	if err != nil {
		return
	}
	defer windows.CloseServiceHandle(h)
	var need, n uint32
	b := make([]byte, 256<<10)
	for i := 0; i < 4; i++ {
		var resume uint32
		err = windows.EnumServicesStatusEx(h, 0, windows.SERVICE_WIN32, windows.SERVICE_ACTIVE, &b[0], uint32(len(b)), &need, &n, &resume, nil)
		if err == nil {
			break
		}
		b = make([]byte, len(b)+int(need))
	}
	if err != nil || n == 0 {
		return
	}
	for _, s := range unsafe.Slice((*windows.ENUM_SERVICE_STATUS_PROCESS)(unsafe.Pointer(&b[0])), n) {
		if id := owner[s.ServiceStatusProcess.ProcessId]; id != "" {
			out = append(out, Service{windows.UTF16PtrToString(s.DisplayName), id, s.ServiceStatusProcess.ProcessId})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return
}

/* ---------- drives and folders ---------- */

type Volume struct {
	Letter  string   `json:"letter"`
	Label   string   `json:"label"`
	FS      string   `json:"fs"`
	Disk    int      `json:"disk"` // -1 when it is not on a disk in this PC
	Size    uint64   `json:"size"`
	Free    uint64   `json:"free"`
	Remote  bool     `json:"remote,omitempty"`
	Stale   bool     `json:"stale,omitempty"` // did not answer in time
	Folders []string `json:"folders"`
}

type volumeCollector struct {
	mu   sync.Mutex
	last map[string]Volume
	busy map[string]bool
}

func (c *volumeCollector) read() []Volume {
	if c.last == nil {
		c.last, c.busy = map[string]Volume{}, map[string]bool{}
	}
	mask, _ := windows.GetLogicalDrives()
	var wg sync.WaitGroup
	present := map[string]bool{}
	for i := 0; i < 26; i++ {
		if mask>>i&1 == 0 {
			continue
		}
		l := string(rune('A' + i))
		present[l] = true
		c.mu.Lock()
		skip := c.busy[l]
		old, had := c.last[l]
		c.busy[l] = true
		c.mu.Unlock()
		if skip {
			continue
		}
		wg.Add(1)
		go func() {
			v := readVolume(l)
			if had {
				v.Folders = old.Folders // read once, so an idle hard disk can stay asleep
			} else if !v.Remote {
				v.Folders = topFolders(l)
			}
			c.mu.Lock()
			c.last[l], c.busy[l] = v, false
			c.mu.Unlock()
			wg.Done()
		}()
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second): // a network drive that hangs must not hold up the rest
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	out := []Volume{}
	for l := range present {
		v, ok := c.last[l]
		if !ok {
			v = Volume{Letter: l, Disk: -1, Remote: true, Folders: []string{}}
		}
		v.Stale = c.busy[l]
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Letter < out[j].Letter })
	return out
}

func readVolume(l string) Volume {
	v := Volume{Letter: l, Disk: -1, Folders: []string{}}
	root := u16(l + `:\`)
	v.Remote = windows.GetDriveType(root) == windows.DRIVE_REMOTE
	label, fs := make([]uint16, 261), make([]uint16, 261)
	if windows.GetVolumeInformation(root, &label[0], 261, nil, nil, nil, &fs[0], 261) == nil {
		v.Label, v.FS = windows.UTF16ToString(label), windows.UTF16ToString(fs)
	}
	var avail uint64
	windows.GetDiskFreeSpaceEx(root, &avail, &v.Size, &v.Free)
	// Google Drive and similar show up as local disks; a real one is a HarddiskVolume.
	if !strings.HasPrefix(dosDevice(l), `\Device\HarddiskVolume`) {
		v.Remote = true
	} else if h, err := openDev(`\\.\` + l + ":"); err == nil {
		b := make([]byte, 512)
		var n uint32
		if windows.DeviceIoControl(h, 0x560000, nil, 0, &b[0], 512, &n, nil) == nil && at[uint32](b, 0) > 0 {
			v.Disk = int(at[uint32](b, 8))
		}
		windows.CloseHandle(h)
	}
	if v.Disk < 0 {
		v.Remote = true
	}
	return v
}

func hidden(path string) bool {
	a, err := windows.GetFileAttributes(u16(path))
	return err != nil || a&(windows.FILE_ATTRIBUTE_HIDDEN|windows.FILE_ATTRIBUTE_SYSTEM) != 0
}

func topFolders(l string) []string {
	out := []string{}
	es, _ := os.ReadDir(l + `:\`)
	for _, e := range es {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && !strings.HasPrefix(e.Name(), "$") && !hidden(l+`:\`+e.Name()) {
			out = append(out, e.Name())
		}
	}
	return out
}

// Entry is a name, size and date. File contents are never read.
type Entry struct {
	Name string `json:"name"`
	Dir  bool   `json:"dir"`
	Size int64  `json:"size"`
	Mod  int64  `json:"mod"`
}

var drivePath = regexp.MustCompile(`^[A-Za-z]:\\`)

func cleanPath(p string) (string, bool) {
	p = filepath.Clean(p)
	return p, drivePath.MatchString(p) && !strings.Contains(p[2:], ":")
}

func listFolder(p string) ([]Entry, bool) {
	type res struct {
		es  []Entry
		err error
	}
	ch := make(chan res, 1)
	go func() {
		ds, err := os.ReadDir(p)
		var es []Entry
		for _, d := range ds {
			if len(es) >= 400 {
				break
			}
			i, err := d.Info()
			if err != nil || strings.HasPrefix(d.Name(), ".") || strings.HasPrefix(d.Name(), "$") || hidden(filepath.Join(p, d.Name())) {
				continue
			}
			es = append(es, Entry{d.Name(), d.IsDir(), i.Size(), i.ModTime().UnixMilli()})
		}
		ch <- res{es, err}
	}()
	select {
	case r := <-ch:
		if r.es == nil {
			r.es = []Entry{}
		}
		return r.es, r.err == nil
	case <-time.After(8 * time.Second):
		return nil, false
	}
}

/* ---------- games and local AI models ---------- */

type Item struct {
	Name string `json:"name"`
	Kind string `json:"kind"` // game, model
	Path string `json:"path"`
	Size uint64 `json:"size"`
}

var vdfRe = regexp.MustCompile(`"([^"]+)"\s+"([^"]*)"`)

func vdf(path string) map[string][]string {
	m := map[string][]string{}
	b, _ := os.ReadFile(path)
	for _, x := range vdfRe.FindAllStringSubmatch(string(b), -1) {
		m[x[1]] = append(m[x[1]], strings.ReplaceAll(x[2], `\\`, `\`))
	}
	return m
}
func first(v []string) string {
	if len(v) == 0 {
		return ""
	}
	return v[0]
}

func library() []Item {
	out := []Item{}
	steam := filepath.Clean(regStr(registry.CURRENT_USER, `Software\Valve\Steam`, "SteamPath"))
	for _, lib := range vdf(filepath.Join(steam, `steamapps\libraryfolders.vdf`))["path"] {
		ms, _ := filepath.Glob(filepath.Join(lib, `steamapps\appmanifest_*.acf`))
		for _, f := range ms {
			m := vdf(f)
			n := first(m["name"])
			size, _ := strconv.ParseUint(first(m["SizeOnDisk"]), 10, 64)
			if n != "" && !strings.Contains(n, "Redistributable") {
				out = append(out, Item{n, "game", filepath.Join(lib, `steamapps\common`, first(m["installdir"])), size})
			}
		}
	}
	models := regStr(registry.CURRENT_USER, "Environment", "OLLAMA_MODELS")
	if models == "" {
		models = filepath.Join(os.Getenv("USERPROFILE"), ".ollama", "models")
	}
	ms, _ := filepath.Glob(filepath.Join(models, `manifests\*\*\*\*`))
	for _, f := range ms {
		var m struct{ Layers []struct{ Size uint64 } }
		b, _ := os.ReadFile(f)
		if json.Unmarshal(b, &m) != nil {
			continue
		}
		var size uint64
		for _, l := range m.Layers {
			size += l.Size
		}
		out = append(out, Item{filepath.Base(filepath.Dir(f)) + ":" + filepath.Base(f), "model", models, size})
	}
	return out
}
