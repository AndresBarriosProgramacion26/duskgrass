//go:build windows

package pcmap

import (
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

/* Putting a setting back. Only settings that belong to this person and need no administrator are listed. What is kept is
   the value exactly as Windows stored it, or that it stored none, so that putting it back leaves no trace of the change. */

// place is where Windows keeps a setting of the person's, and how it is told that the value changed.
type place struct {
	path, name string
	tell       string // the word sent with "settings changed", or one of mouse, pointer, keys, wallpaper
}

const (
	cvPath = `Software\Microsoft\Windows\CurrentVersion\`
	advKey = cvPath + `Explorer\Advanced`
	cdmKey = cvPath + `ContentDeliveryManager`
	persP  = cvPath + `Themes\Personalize`
	consnt = cvPath + `CapabilityAccessManager\ConsentStore\`
)

// places are by the key that Standing gives the setting.
var places = map[string]place{
	"Taskbar/widgets-button":          {advKey, "TaskbarDa", "TraySettings"},
	"Taskbar/task-view-button":        {advKey, "ShowTaskViewButton", "TraySettings"},
	"Taskbar/end-task-on-right-click": {advKey + `\TaskbarDeveloperSettings`, "TaskbarEndTask", "TraySettings"},
	"Taskbar/seconds-in-the-clock":    {advKey, "ShowSecondsInSystemClock", "TraySettings"},
	"Taskbar/taskbar-position":        {advKey, "TaskbarAl", "TraySettings"},
	"Taskbar/taskbar-search":          {cvPath + `Search`, "SearchboxTaskbarMode", "TraySettings"},
	"Files/file-name-endings":         {advKey, "HideFileExt", "ShellState"},
	"Files/hidden-files-shown":        {advKey, "Hidden", "ShellState"},
	"Files/storage-sense":             {cvPath + `StorageSense\Parameters\StoragePolicy`, "01", ""},
	"Files/file-explorer-opens-to":    {advKey, "LaunchTo", "ShellState"},
	"Start/suggestions-in-start":      {advKey, "Start_IrisRecommendations", "TraySettings"},
	"Start/recent-files-in-start":     {advKey, "Start_TrackDocs", "TraySettings"},
	"Start/most-used-apps":            {advKey, "Start_TrackProgs", "TraySettings"},
	"Clipboard/clipboard-history":     {`Software\Microsoft\Clipboard`, "EnableClipboardHistory", ""},
	"Clipboard/clipboard-sync":        {`Software\Microsoft\Clipboard`, "CloudClipboardAutomaticUpload", ""},
	"Privacy/tailored-experiences":    {cvPath + `Privacy`, "TailoredExperiencesWithDiagnosticDataEnabled", ""},
	"Privacy/tips-and-suggestions":    {cdmKey, "SubscribedContent-338389Enabled", ""},
	"Privacy/suggestions-in-settings": {cdmKey, "SubscribedContent-338393Enabled", ""},
	"Privacy/automatic-app-installs":  {cdmKey, "SilentInstalledAppsEnabled", ""},
	"Privacy/advertising-id":          {cvPath + `AdvertisingInfo`, "Enabled", ""},
	"Privacy/microphone-access":       {consnt + `microphone`, "Value", ""},
	"Privacy/camera-access":           {consnt + `webcam`, "Value", ""},
	"System/resume-from-phone":        {cvPath + `CrossDeviceResume\Configuration`, "IsResumeAllowed", ""},
	"Performance/game-mode":           {`Software\Microsoft\GameBar`, "AutoGameModeEnabled", ""},
	"Performance/game-recording":      {`System\GameConfigStore`, "GameDVR_Enabled", ""},
	"Look/app-colours":                {persP, "AppsUseLightTheme", "ImmersiveColorSet"},
	"Look/transparency":               {persP, "EnableTransparency", "ImmersiveColorSet"},
	"Look/still-wallpaper":            {`Control Panel\Desktop`, "WallPaper", "wallpaper"},
	"Sound/lower-sound-during-calls":  {`Software\Microsoft\Multimedia\Audio`, "UserDuckingPreference", ""},
	"Controls/mouse-acceleration":     {`Control Panel\Mouse`, "MouseSpeed", "mouse"},
	"Controls/pointer-speed":          {`Control Panel\Mouse`, "MouseSensitivity", "pointer"},
	"Controls/key-repeat-rate":        {`Control Panel\Keyboard`, "KeyboardSpeed", "keys"},
	"AI/ollama-context":               {`Environment`, "OLLAMA_CONTEXT_LENGTH", "Environment"},
	"AI/ollama-keeps-models":          {`Environment`, "OLLAMA_KEEP_ALIVE", "Environment"},
}

const powerPlan = "Performance/power-plan"

// stored is a setting's value as it is stored now, in a form that can be written back.
func stored(key string) string {
	if key == powerPlan {
		var g *windows.GUID
		if r, ok := call(powrprof.NewProc("PowerGetActiveScheme"), 0, ptr(&g)); !ok || r != 0 || g == nil {
			return ""
		}
		defer windows.LocalFree(windows.Handle(uintptr(unsafe.Pointer(g))))
		return "g:" + g.String()
	}
	p, ok := places[key]
	if !ok {
		return ""
	}
	return rawValue(registry.CURRENT_USER, p.path, p.name)
}

func rawValue(root registry.Key, path, name string) string {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return "-"
	}
	if err != nil {
		return ""
	}
	defer k.Close()
	_, kind, err := k.GetValue(name, nil)
	if errors.Is(err, registry.ErrNotExist) {
		return "-"
	}
	switch kind {
	case registry.DWORD, registry.QWORD:
		if v, _, err := k.GetIntegerValue(name); err == nil {
			return map[uint32]string{registry.DWORD: "d:", registry.QWORD: "q:"}[kind] + strconv.FormatUint(v, 10)
		}
	case registry.SZ, registry.EXPAND_SZ:
		if v, _, err := k.GetStringValue(name); err == nil {
			return map[uint32]string{registry.SZ: "s:", registry.EXPAND_SZ: "e:"}[kind] + v
		}
	case registry.BINARY:
		if v, _, err := k.GetBinaryValue(name); err == nil {
			return "b:" + hex.EncodeToString(v)
		}
	}
	return ""
}

func writeRaw(root registry.Key, path, name, back string) error {
	k, _, err := registry.CreateKey(root, path, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if back == "-" {
		if err := k.DeleteValue(name); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		return nil
	}
	kind, v, ok := strings.Cut(back, ":")
	if !ok {
		return errors.New("unreadable")
	}
	switch kind {
	case "d", "q":
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			return err
		}
		if kind == "d" {
			return k.SetDWordValue(name, uint32(n))
		}
		return k.SetQWordValue(name, n)
	case "s":
		return k.SetStringValue(name, v)
	case "e":
		return k.SetExpandStringValue(name, v)
	case "b":
		b, err := hex.DecodeString(v)
		if err != nil {
			return err
		}
		return k.SetBinaryValue(name, b)
	}
	return errors.New("unreadable")
}

// CanPutBack says whether PutBack knows this setting.
func CanPutBack(key string) bool { _, ok := places[key]; return ok || key == powerPlan }

var errNotLet = errors.New("Windows did not let that be changed")

// PutBack writes a setting as it was, tells Windows, and reads it again.
func PutBack(key, back string) error {
	if back == "" || !CanPutBack(key) {
		return errNotLet
	}
	if key == powerPlan {
		g, err := windows.GUIDFromString(strings.TrimPrefix(back, "g:"))
		if err != nil {
			return errNotLet
		}
		if r, ok := call(powrprof.NewProc("PowerSetActiveScheme"), 0, ptr(&g)); !ok || r != 0 {
			return errors.New("That power plan is not there any more")
		}
		return nil
	}
	p := places[key]
	if writeRaw(registry.CURRENT_USER, p.path, p.name, back) != nil {
		return errNotLet
	}
	tell(p, back)
	if rawValue(registry.CURRENT_USER, p.path, p.name) != back {
		return errNotLet
	}
	return nil
}

// tell makes the change felt at once, where Windows has a way to.
func tell(p place, back string) {
	spi := user32.NewProc("SystemParametersInfoW")
	const saveAndTell = 3
	_, v, _ := strings.Cut(back, ":")
	n, _ := strconv.Atoi(v)
	switch p.tell {
	case "":
	case "mouse": // the three numbers that make up acceleration; the thresholds stay as they are
		var m [3]int32
		if r, ok := call(spi, 3, 0, ptr(&m), 0); ok && r != 0 {
			m[2] = int32(n)
			call(spi, 4, 0, ptr(&m), saveAndTell)
		}
	case "pointer":
		if n >= 1 && n <= 20 {
			call(spi, 0x71, 0, uintptr(n), saveAndTell)
		}
	case "keys":
		if n >= 0 && n <= 31 && v != "" {
			call(spi, 0x0B, uintptr(n), 0, saveAndTell)
		}
	case "wallpaper":
		call(spi, 0x14, 0, ptr(u16(v)), saveAndTell)
	default:
		var r uintptr
		call(user32.NewProc("SendMessageTimeoutW"), 0xffff, 0x1A, 0, ptr(u16(p.tell)), 2, 1000, ptr(&r)) // WM_SETTINGCHANGE to every window
	}
}
