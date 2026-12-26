//go:build windows

package main

// Opening files here. Windows lists Duskgrass under "Open with" for the kinds it can show itself, and a file opened
// that way is shown in the files area of the Duskgrass that is already running. Which program opens a kind by default
// stays the person's choice: Windows guards it, and Duskgrass does not get round that.

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// The kinds Duskgrass shows or edits whole. Word and PowerPoint files are left out: only their beginning is shown here.
var openKinds = []string{
	".jpg", ".jpeg", ".jfif", ".png", ".gif", ".webp", ".avif", ".bmp",
	".mp4", ".m4v", ".webm",
	".mp3", ".m4a", ".aac", ".wav", ".flac", ".ogg", ".oga", ".opus",
	".pdf",
	".csv", ".tsv", ".xlsx",
	".txt", ".md", ".log", ".ini", ".json", ".toml", ".yaml", ".yml", ".conf",
	".zip", ".7z", ".rar", ".tar", ".gz", ".tgz",
}

const (
	progID     = "Duskgrass.File"
	classes    = `Software\Classes\`
	appsList   = `Software\RegisteredApplications`
	abilities  = `Software\Duskgrass\Capabilities`
	userChoice = `Software\Microsoft\Windows\CurrentVersion\Explorer\FileExts\`
)

func openFileEvent() string { return `Local\FieldOpen` + apart }

// The second Duskgrass leaves the file's path here for the first.
func openNext() string { return data("open-next" + strings.ToLower(apart)) }

// handOver gives the running Duskgrass a file to show.
func handOver(path string) bool {
	os.MkdirAll(filepath.Dir(openNext()), 0o700)
	if os.WriteFile(openNext(), []byte(path), 0o600) != nil {
		return false
	}
	e, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, u16(openFileEvent()))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(e)
	return windows.SetEvent(e) == nil
}

// takeOver reads what was handed over, once.
func takeOver() string {
	b, err := os.ReadFile(openNext())
	if err != nil {
		return ""
	}
	os.Remove(openNext())
	return string(b)
}

// showOutside shows a file that was opened from outside. What the files area cannot reach, Windows is asked about.
func (h *hub) showOutside(path string) {
	p, err := filepath.Abs(path)
	if path == "" || err != nil {
		return
	}
	if _, i, err := oneFile(filepath.Dir(p), filepath.Base(p)); err != nil || i.IsDir() {
		openWith(p) // a network share, or gone by now
		return
	}
	h.mu.Lock()
	waiting := h.mains == 0
	if waiting {
		h.toShow = p
	}
	h.mu.Unlock()
	if !waiting {
		h.send("page", "file "+p)
	}
}

// openWith has Windows ask which program should open the file.
func openWith(p string) error {
	if windows.ShellExecute(0, u16("openas"), u16(p), nil, nil, windows.SW_SHOWNORMAL) != nil {
		return errors.New("Windows could not open it")
	}
	return nil
}

// openOutside is the Open button. A kind that opens here by default would only come back here, so Windows asks instead.
func openOutside(p string) error {
	if opensHere(filepath.Ext(p)) {
		return openWith(p)
	}
	return open(p)
}

func opensHere(ext string) bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, userChoice+strings.ToLower(ext)+`\UserChoice`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, _ := k.GetStringValue("ProgId")
	return v == progID
}

func openLine(exe string) string { return `"` + exe + `" --open="%1"` }

// filesOn says whether Windows offers this copy of Duskgrass for opening files.
func filesOn() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, classes+progID+`\shell\open\command`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, _ := k.GetStringValue("")
	return v == openLine(ownExe())
}

func write(path string, values map[string]string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	for name, v := range values {
		if err := k.SetStringValue(name, v); err != nil {
			return err
		}
	}
	return nil
}

// drop removes one value, and nothing when it is not there.
func drop(path, name string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err == registry.ErrNotExist {
		return nil
	}
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.DeleteValue(name); err != registry.ErrNotExist {
		return err
	}
	return nil
}

// dropKeys removes keys, deepest first, and leaves one that still holds something of someone else's.
func dropKeys(paths ...string) error {
	for _, p := range paths {
		if err := registry.DeleteKey(registry.CURRENT_USER, p); err != nil && err != registry.ErrNotExist {
			return err
		}
	}
	return nil
}

// setFiles puts Duskgrass in Windows' "Open with" list, or takes it out again. Only this person's part of the registry is written.
func setFiles(on bool) error {
	defer filesChanged()
	refused := errors.New("Windows did not allow that")
	if !on {
		for _, e := range openKinds {
			if drop(classes+e+`\OpenWithProgids`, progID) != nil {
				return refused
			}
		}
		if drop(appsList, title) != nil || dropKeys(
			classes+progID+`\shell\open\command`, classes+progID+`\shell\open`, classes+progID+`\shell`, classes+progID+`\DefaultIcon`, classes+progID,
			abilities+`\FileAssociations`, abilities, `Software\Duskgrass`) != nil {
			return refused
		}
		return nil
	}
	exe := ownExe()
	kinds := map[string]string{}
	for _, e := range openKinds {
		kinds[e] = progID
		if write(classes+e+`\OpenWithProgids`, map[string]string{progID: ""}) != nil {
			return refused
		}
	}
	for _, k := range []struct {
		path   string
		values map[string]string
	}{
		{classes + progID, map[string]string{"": "Duskgrass file", "FriendlyTypeName": "Duskgrass file"}},
		{classes + progID + `\DefaultIcon`, map[string]string{"": `"` + exe + `",0`}},
		{classes + progID + `\shell\open`, map[string]string{"FriendlyAppName": title}},
		{classes + progID + `\shell\open\command`, map[string]string{"": openLine(exe)}},
		{abilities, map[string]string{"ApplicationName": title, "ApplicationDescription": "Shows pictures, video, music, PDFs, tables, text and archives"}},
		{abilities + `\FileAssociations`, kinds},
		{appsList, map[string]string{title: abilities}},
	} {
		if write(k.path, k.values) != nil {
			return refused
		}
	}
	return nil
}

// filesChanged tells Explorer to read the list again.
func filesChanged() {
	syscall.SyscallN(windows.NewLazySystemDLL("shell32.dll").NewProc("SHChangeNotify").Addr(), 0x08000000, 0, 0, 0) // SHCNE_ASSOCCHANGED
}

// chooseDefaults opens Windows' own page where the person picks what opens each kind.
func chooseDefaults() error { return open("ms-settings:defaultapps?registeredAppUser=" + title) }
