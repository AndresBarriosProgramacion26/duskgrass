//go:build windows

package pcmap

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

/* ---------- what this PC adds to Windows: modes, headphone EQ, live wallpaper, local AI ---------- */

// Extra is read with the slow things. Every part is optional: what is not installed stays empty.
type Extra struct {
	Modes     []Mode    `json:"modes"`
	Desktops  []Desktop `json:"desktops"`
	EQ        *EQ       `json:"eq"`
	Wallpaper string    `json:"wallpaper"`
	AI        *AI       `json:"ai"`
}
type Mode struct {
	Name       string   `json:"name"`
	On         bool     `json:"on"`
	Key        string   `json:"key"`
	Brightness string   `json:"brightness"`
	Warmth     string   `json:"warmth"`
	EQ         string   `json:"eq"`
	Desktop    string   `json:"desktop"`
	Layout     string   `json:"layout"`
	Apps       []string `json:"apps"`
	Minimise   bool     `json:"minimise"`
}
type Desktop struct {
	Name string `json:"name"`
	On   bool   `json:"on"`
}
type EQ struct {
	Preset string `json:"preset"`
	About  string `json:"about"`
	Device string `json:"device"`
	Preamp string `json:"preamp"`
	Bands  int    `json:"bands"`
}
type AI struct {
	Up     bool    `json:"up"`
	Loaded []Model `json:"loaded"`
}
type Model struct {
	Name    string `json:"name"`
	Size    uint64 `json:"size"`
	VRAM    uint64 `json:"vram"`
	Context int    `json:"context"`
}

func extra(ollama bool) Extra {
	return Extra{modes(), desktops(), equaliser(), wallpaper(), localAI(ollama)}
}

// small reads a short settings file, without the mark some editors put at its start.
func small(path string) []byte {
	if i, err := os.Stat(path); err != nil || i.Size() > 1<<20 {
		return nil
	}
	b, _ := os.ReadFile(path)
	return bytes.TrimPrefix(b, []byte("\ufeff"))
}

// The modes, when someone has them, live beside this program's own folder.
func modesDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "modes"
	}
	return filepath.Join(filepath.Dir(filepath.Dir(exe)), "modes")
}

func modes() []Mode {
	out := []Mode{}
	dir := modesDir()
	_, now, _ := strings.Cut(strings.TrimSpace(string(small(filepath.Join(dir, "state.txt")))), " ")
	var m *Mode
	for _, l := range strings.Split(string(small(filepath.Join(dir, "modes.ini"))), "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") {
			m = nil
			if n := strings.Trim(l, "[]"); n != "" && n != "Settings" && n != "Apps" {
				out = append(out, Mode{Name: n, On: strings.EqualFold(n, now), Key: "Ctrl+Alt+Shift+" + strconv.Itoa(len(out)+1), Apps: []string{}})
				m = &out[len(out)-1]
			}
			continue
		}
		k, v, ok := strings.Cut(l, "=")
		if m == nil || !ok || strings.HasPrefix(l, ";") {
			continue
		}
		switch v = strings.TrimSpace(v); strings.ToLower(strings.TrimSpace(k)) {
		case "brightness":
			m.Brightness = v
		case "warmth":
			m.Warmth = v
		case "eq":
			m.EQ = v
		case "desktop":
			m.Desktop = v
		case "layout":
			m.Layout = v
		case "minimise":
			m.Minimise = strings.EqualFold(v, "yes")
		case "apps":
			for _, a := range strings.Split(v, "|") {
				if n, _, ok := strings.Cut(a, ":"); ok {
					m.Apps = append(m.Apps, strings.TrimSpace(n))
				}
			}
		}
	}
	return out
}

func desktops() []Desktop {
	const path = `Software\Microsoft\Windows\CurrentVersion\Explorer\VirtualDesktops`
	out := []Desktop{}
	h, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err != nil {
		return out
	}
	defer h.Close()
	ids, _, _ := h.GetBinaryValue("VirtualDesktopIDs")
	now, _, _ := h.GetBinaryValue("CurrentVirtualDesktop")
	for i := 0; i+16 <= len(ids); i += 16 {
		n := regStr(registry.CURRENT_USER, path+`\Desktops\`+at[windows.GUID](ids, i).String(), "Name")
		if n == "" {
			n = "Desktop " + strconv.Itoa(i/16+1)
		}
		out = append(out, Desktop{n, bytes.Equal(ids[i:i+16], now)})
	}
	return out
}

var includeRe = regexp.MustCompile(`(?m)^\s*Include:\s*modes-([\w-]+)\.txt`)

func equaliser() *EQ {
	dir := filepath.Join(os.Getenv("ProgramFiles"), "EqualizerAPO", "config")
	m := includeRe.FindSubmatch(small(filepath.Join(dir, "modes-active.txt")))
	if m == nil {
		return nil
	}
	e := &EQ{Preset: string(m[1])}
	for _, l := range strings.Split(string(small(filepath.Join(dir, "modes-"+e.Preset+".txt"))), "\n") {
		l = strings.TrimSpace(l)
		k, v, _ := strings.Cut(l, ":")
		v = strings.TrimSpace(v)
		switch {
		case strings.HasPrefix(l, "#"):
			if e.About == "" {
				e.About, _, _ = strings.Cut(v, ".")
			}
		case k == "Device":
			e.Device = v
		case k == "Preamp":
			e.Preamp = v
		case strings.HasPrefix(k, "Filter") && strings.HasPrefix(v, "ON"):
			e.Bands++
		}
	}
	return e
}

// wallpaper is the name of what Lively is set to play.
func wallpaper() string {
	var l []struct{ LivelyInfoPath string }
	if json.Unmarshal(small(filepath.Join(os.Getenv("LOCALAPPDATA"), "Lively Wallpaper", "WallpaperLayout.json")), &l) != nil || len(l) == 0 {
		return ""
	}
	var i struct{ Title string }
	json.Unmarshal(small(filepath.Join(l[0].LivelyInfoPath, "LivelyInfo.json")), &i)
	if i.Title == "" {
		return filepath.Base(l[0].LivelyInfoPath)
	}
	return i.Title
}

var local = &http.Client{Timeout: 700 * time.Millisecond, Transport: &http.Transport{DisableKeepAlives: true}}

// localAI asks Ollama, on this PC only, which models are in memory. Asking does not load or keep one.
func localAI(running bool) *AI {
	a := &AI{Loaded: []Model{}}
	if !running {
		return a
	}
	r, err := local.Get("http://127.0.0.1:11434/api/ps")
	if err != nil {
		return a
	}
	defer r.Body.Close()
	var ps struct {
		Models []struct {
			Name    string
			Size    uint64
			VRAM    uint64 `json:"size_vram"`
			Context int    `json:"context_length"`
		}
	}
	a.Up = json.NewDecoder(r.Body).Decode(&ps) == nil
	for _, m := range ps.Models {
		a.Loaded = append(a.Loaded, Model{m.Name, m.Size, m.VRAM, m.Context})
	}
	return a
}

/* ---------- more settings ---------- */

func moreSettings(add func(group, name, value, uri string, links ...string), acValue func(sub, set string) (uint64, bool)) {
	cu, lm := registry.CURRENT_USER, registry.LOCAL_MACHINE
	const (
		cv  = `Software\Microsoft\Windows\CurrentVersion\`
		adv = cv + `Explorer\Advanced`
		cdm = cv + `ContentDeliveryManager`
		ccs = `SYSTEM\CurrentControlSet\`
		pol = `SOFTWARE\Policies\Microsoft\`
	)
	// On/off switches. A missing def means: say nothing when Windows has not stored a choice.
	for _, s := range []struct {
		group, name string
		k           registry.Key
		path, value string
		on          uint64
		def, uri    string
		link        string
	}{
		{"Taskbar", "Widgets button", cu, adv, "TaskbarDa", 1, "", "taskbar", "app:explorer"},
		{"Taskbar", "Task view button", cu, adv, "ShowTaskViewButton", 1, "On", "taskbar", "app:explorer"},
		{"Taskbar", "End task on right-click", cu, adv + `\TaskbarDeveloperSettings`, "TaskbarEndTask", 1, "Off", "developers", "app:explorer"},
		{"Taskbar", "Seconds in the clock", cu, adv, "ShowSecondsInSystemClock", 1, "Off", "taskbar", "app:explorer"},
		{"Files", "File name endings", cu, adv, "HideFileExt", 0, "Off", "", "app:explorer"},
		{"Files", "Hidden files shown", cu, adv, "Hidden", 1, "Off", "", "app:explorer"},
		{"Files", "Long file paths", lm, ccs + `Control\FileSystem`, "LongPathsEnabled", 1, "Off", "", ""},
		{"Files", "Storage Sense", cu, cv + `StorageSense\Parameters\StoragePolicy`, "01", 1, "", "storagesense", ""},
		{"Start", "Suggestions in Start", cu, adv, "Start_IrisRecommendations", 1, "On", "personalization-start", ""},
		{"Start", "Recent files in Start", cu, adv, "Start_TrackDocs", 1, "On", "personalization-start", ""},
		{"Start", "Most used apps", cu, adv, "Start_TrackProgs", 1, "", "privacy-general", ""},
		{"Clipboard", "Clipboard history", cu, `Software\Microsoft\Clipboard`, "EnableClipboardHistory", 1, "Off", "clipboard", ""},
		{"Clipboard", "Clipboard sync", cu, `Software\Microsoft\Clipboard`, "CloudClipboardAutomaticUpload", 1, "", "clipboard", ""},
		{"Privacy", "Tailored experiences", cu, cv + `Privacy`, "TailoredExperiencesWithDiagnosticDataEnabled", 1, "", "privacy-feedback", ""},
		{"Privacy", "Tips and suggestions", cu, cdm, "SubscribedContent-338389Enabled", 1, "", "notifications", ""},
		{"Privacy", "Suggestions in Settings", cu, cdm, "SubscribedContent-338393Enabled", 1, "", "privacy-general", ""},
		{"Privacy", "Automatic app installs", cu, cdm, "SilentInstalledAppsEnabled", 1, "", "", ""},
		{"Privacy", "Web results in search", cu, pol + `Windows\Explorer`, "DisableSearchBoxSuggestions", 0, "On", "", ""},
		{"Windows AI", "Click to Do", lm, pol + `Windows\WindowsAI`, "DisableClickToDo", 0, "", "", ""},
		{"Windows AI", "Recall snapshots", lm, pol + `Windows\WindowsAI`, "DisableAIDataAnalysis", 0, "", "", ""},
		{"Windows AI", "Widgets board", lm, pol + `Dsh`, "AllowNewsAndInterests", 1, "", "", ""},
		{"System", "Resume from phone", cu, cv + `CrossDeviceResume\Configuration`, "IsResumeAllowed", 1, "", "", ""},
		{"System", "Fast startup", lm, ccs + `Control\Session Manager\Power`, "HiberbootEnabled", 1, "", "powersleep", "board"},
		{"System", "Hibernation", lm, ccs + `Control\Power`, "HibernateEnabled", 1, "", "powersleep", "memory"},
		{"System", "Developer mode", lm, `SOFTWARE\Microsoft\Windows\CurrentVersion\AppModelUnlock`, "AllowDevelopmentWithoutDevLicense", 1, "Off", "developers", ""},
		{"System", "Remote Desktop", lm, ccs + `Control\Terminal Server`, "fDenyTSConnections", 0, "", "remotedesktop", ""},
		{"System", "Proxy", cu, cv + `Internet Settings`, "ProxyEnable", 1, "Off", "network-proxy", ""},
		{"Security", "Firewall, private networks", lm, ccs + `Services\SharedAccess\Parameters\FirewallPolicy\StandardProfile`, "EnableFirewall", 1, "", "windowsdefender", ""},
		{"Security", "Firewall, public networks", lm, ccs + `Services\SharedAccess\Parameters\FirewallPolicy\PublicProfile`, "EnableFirewall", 1, "", "windowsdefender", ""},
		{"Security", "Administrator prompts", lm, `SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System`, "EnableLUA", 1, "", "", ""},
		{"Security", "Vulnerable driver blocking", lm, ccs + `Control\CI\Config`, "VulnerableDriverBlocklistEnable", 1, "", "windowsdefender", ""},
	} {
		v, ok := regInt(s.k, s.path, s.value)
		text := s.def
		if ok {
			text = onOff(v, s.on)
		}
		uri := ""
		if s.uri != "" {
			uri = "ms-settings:" + s.uri
		}
		var links []string
		if s.link != "" {
			links = []string{s.link}
		}
		add(s.group, s.name, text, uri, links...)
	}
	// Choices with more than two answers.
	for _, s := range []struct {
		group, name string
		k           registry.Key
		path, value string
		def, uri    string
		text        map[uint64]string
		links       []string
	}{
		{"Taskbar", "Taskbar position", cu, adv, "TaskbarAl", "Centre", "taskbar", map[uint64]string{0: "Left", 1: "Centre"}, []string{"app:explorer"}},
		{"Taskbar", "Taskbar search", cu, cv + `Search`, "SearchboxTaskbarMode", "", "taskbar", map[uint64]string{0: "Hidden", 1: "Icon", 2: "Box", 3: "Icon and label"}, []string{"app:explorer"}},
		{"Files", "File Explorer opens to", cu, adv, "LaunchTo", "", "", map[uint64]string{1: "This PC", 2: "Home", 3: "Downloads"}, []string{"app:explorer"}},
		{"Security", "Smart App Control", lm, ccs + `Control\CI\Policy`, "VerifiedAndReputablePolicyState", "", "windowsdefender", map[uint64]string{0: "Off", 1: "On", 2: "Evaluating"}, nil},
		{"Sound", "Lower sound during calls", cu, `Software\Microsoft\Multimedia\Audio`, "UserDuckingPreference", "By 80%", "", map[uint64]string{0: "Mute others", 1: "By 80%", 2: "By 50%", 3: "Off"}, []string{"audio"}},
	} {
		v, ok := regInt(s.k, s.path, s.value)
		text := s.def
		if ok {
			text = s.text[v]
		}
		uri := ""
		if s.uri != "" {
			uri = "ms-settings:" + s.uri
		}
		add(s.group, s.name, text, uri, s.links...)
	}

	// The power plan's own values, for when the PC is plugged in.
	minutes := func(v uint64) string {
		if v == 0 {
			return "Never"
		}
		return strconv.FormatUint(v/60, 10) + " min"
	}
	percent := func(v uint64) string { return strconv.FormatUint(v, 10) + "%" }
	pick := func(names ...string) func(uint64) string {
		return func(v uint64) string {
			if v < uint64(len(names)) {
				return names[v]
			}
			return ""
		}
	}
	const cpuSub = "{54533251-82be-4824-96c1-47b60b740d00}"
	for _, p := range []struct {
		name, sub, set string
		text           func(uint64) string
		link           string
	}{
		{"Screen turns off after", "{7516b95f-f776-4464-8c53-06167f40cc99}", "{3c0bc021-c8a8-4e07-a973-6b14cbcb2b7e}", minutes, "display"},
		{"PC sleeps after", "{238c9fa8-0aad-41ed-83f4-97be242c8f20}", "{29f6c1db-86da-48c5-9fdb-f2b67b1f44da}", minutes, "board"},
		{"PCI Express power saving", "{501a4d13-42af-4429-9fd1-a8218c268e20}", "{ee12f906-d277-404b-b6da-e5fa1a576df5}", pick("Off", "Moderate", "Maximum"), "gpu"},
		{"Processor lowest speed", cpuSub, "{893dee8e-2bef-41e0-89c6-b55d0929964c}", percent, "cpu"},
		{"Processor highest speed", cpuSub, "{bc5038f7-23e0-4960-96da-33abaf5935ec}", percent, "cpu"},
		{"Processor boost", cpuSub, "{be337238-0d82-4146-a960-4f3749d470c7}", pick("Off", "On", "Aggressive", "Efficient on", "Efficient aggressive", "Aggressive at guaranteed", "Efficient aggressive at guaranteed"), "cpu"},
		{"Cores kept awake", cpuSub, "{0cc5b647-c1df-4637-891a-dec35c318583}", func(v uint64) string { return "At least " + percent(v) }, "cpu"},
	} {
		if v, ok := acValue(p.sub, p.set); ok {
			add("Power", p.name, p.text(v), "ms-settings:powersleep", p.link)
		}
	}

	if v := regStr(cu, `Control Panel\Keyboard`, "KeyboardDelay"); v != "" {
		add("Controls", "Key repeat delay", v+" of 3", "ms-settings:keyboard", "keyboard")
	}
	if v := regStr(cu, `Control Panel\Desktop`, "WheelScrollLines"); v != "" {
		add("Controls", "Wheel scroll", v+" lines", "ms-settings:mousetouchpad", "mouse")
	}
	for path, name := range map[string]string{"StickyKeys": "Sticky keys shortcut", "Keyboard Response": "Filter keys shortcut", "ToggleKeys": "Toggle keys shortcut"} {
		if v, err := strconv.ParseUint(regStr(cu, `Control Panel\Accessibility\`+path, "Flags"), 10, 32); err == nil {
			add("Controls", name, onOff(v&4, 4), "ms-settings:easeofaccess-keyboard", "keyboard")
		}
	}
	if v := regStr(cu, `Control Panel\Desktop\WindowMetrics`, "MinAnimate"); v != "" {
		add("Look", "Window animations", map[bool]string{true: "On", false: "Off"}[v == "1"], "ms-settings:easeofaccess-visualeffects", "app:dwm")
	}
	if v := regStr(cu, cv+`CapabilityAccessManager\ConsentStore\location`, "Value"); v != "" {
		add("Privacy", "Location access", map[bool]string{true: "On", false: "Off"}[v == "Allow"], "ms-settings:privacy-location")
	}
	if a, ok := regInt(lm, `SOFTWARE\Microsoft\WindowsUpdate\UX\Settings`, "ActiveHoursStart"); ok {
		if b, ok := regInt(lm, `SOFTWARE\Microsoft\WindowsUpdate\UX\Settings`, "ActiveHoursEnd"); ok {
			add("System", "No update restarts", strconv.FormatUint(a, 10)+":00 to "+strconv.FormatUint(b, 10)+":00", "ms-settings:windowsupdate", "board")
		}
	}

	// Apps told which graphics card to use.
	if h, err := registry.OpenKey(cu, `Software\Microsoft\DirectX\UserGpuPreferences`, registry.QUERY_VALUE); err == nil {
		names, _ := h.ReadValueNames(-1)
		links, n := []string{"gpu"}, 0
		for _, p := range names {
			if v, _, err := h.GetStringValue(p); err == nil && strings.Contains(v, "GpuPreference=2") {
				n++
				if m := exeRe.FindStringSubmatch(p); m != nil {
					links = append(links, "app:"+strings.ToLower(m[1]))
				}
			}
		}
		h.Close()
		if n > 0 {
			add("Performance", "Apps set to the fast graphics card", strconv.Itoa(n), "ms-settings:display-advancedgraphics", links...)
		}
	}

	var pt struct{ Enabled map[string]bool }
	json.Unmarshal(small(filepath.Join(os.Getenv("LOCALAPPDATA"), `Microsoft\PowerToys\settings.json`)), &pt)
	for n, on := range pt.Enabled {
		if on {
			add("PowerToys", n, "On", "", "app:powertoys")
		}
	}
	for v, name := range map[string]string{"OLLAMA_MAX_LOADED_MODELS": "Ollama models at once", "OLLAMA_NUM_PARALLEL": "Ollama answers at once", "OLLAMA_FLASH_ATTENTION": "Ollama flash attention", "OLLAMA_KV_CACHE_TYPE": "Ollama memory format"} {
		s := regStr(cu, "Environment", v)
		if v == "OLLAMA_FLASH_ATTENTION" && s != "" {
			s = map[bool]string{true: "On", false: "Off"}[s == "1" || strings.EqualFold(s, "true")]
		}
		add("AI", name, s, "", "app:ollama", "gpu")
	}
}
