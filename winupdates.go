//go:build windows

package main

// What waits besides programs: Windows' security updates and drivers, and games. The update itself comes from Microsoft or from
// Steam. Duskgrass finds it, says what it means, and starts it after a yes. Firmware is only shown.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	changelog "field/history"
	"field/queue"
	"field/shop"
	"field/yes"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// lookForUpdates needs no administrator, and nothing of the person's is part of it.
const lookForUpdates = `$ErrorActionPreference='Stop'
[Console]::OutputEncoding=[Text.Encoding]::UTF8
$found=(New-Object -ComObject Microsoft.Update.Session).CreateUpdateSearcher().Search('IsInstalled=0 and IsHidden=0').Updates
$waiting=@(foreach($u in $found){@{title=$u.Title;type=[int]$u.Type;kinds=@($u.Categories|ForEach-Object{$_.CategoryID});extra=[bool]$u.BrowseOnly;size=[long]$u.MaxDownloadSize;reboot=($u.InstallationBehavior.RebootBehavior -ne 0);id=$u.Identity.UpdateID;class=[string]$u.DriverClass;undo=[bool]$u.IsUninstallable;eula=(-not $u.EulaAccepted)}})
$last=''
try{$d=(New-Object -ComObject Microsoft.Update.AutoUpdate).Results.LastInstallationSuccessDate; if($d){$last=([datetime]$d).ToLocalTime().ToString('yyyy-MM-dd')}}catch{}
@{last=$last;waiting=$waiting}|ConvertTo-Json -Depth 4 -Compress`

// powershellSays runs a script of ours with the person's own rights and gives what it printed.
func powershellSays(ctx context.Context, script string) (string, error) {
	c := exec.CommandContext(ctx, filepath.Join(whoAmI().WinDir, `System32\WindowsPowerShell\v1.0\powershell.exe`), "-NoProfile", "-NonInteractive", "-Command", script)
	c.SysProcAttr = &windows.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	out, err := c.Output()
	return string(out), err
}

func windowsUpdates(ctx context.Context) (shop.WindowsUpdates, error) {
	ctx, stop := context.WithTimeout(ctx, 2*time.Minute)
	defer stop()
	out, err := powershellSays(ctx, lookForUpdates)
	if err != nil {
		return shop.WindowsUpdates{}, errors.New("Windows Update could not be asked. The PC may be offline")
	}
	u, err := shop.Windows(out)
	if err == nil {
		offeredUpdates.Lock()
		offeredUpdates.list = u.Waiting
		offeredUpdates.Unlock()
	}
	return u, err
}

// offeredUpdates is what Windows listed last. Only that can be installed.
var offeredUpdates struct {
	sync.Mutex
	list []shop.Waiting
}

// restorePoints says whether Windows keeps restore points on this PC.
func restorePoints() bool {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion\SystemRestore`, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return false
	}
	defer k.Close()
	n, _, err := k.GetIntegerValue("RPSessionInterval")
	return err == nil && n > 0
}

func windowsUpdatePlan(h *hub, id string) (q yes.Question, run func() error, err error) {
	offeredUpdates.Lock()
	i := slices.IndexFunc(offeredUpdates.list, func(w shop.Waiting) bool { return w.ID != "" && w.ID == id })
	var u shop.Waiting
	if i >= 0 {
		u = offeredUpdates.list[i]
	}
	offeredUpdates.Unlock()
	if i < 0 {
		return q, nil, errors.New("Look for updates first: under Programs, Updates")
	}
	q = yes.Question{Title: "Install " + u.Name + "?", Yes: "Install it", Lines: []string{}, Grave: u.Grave}
	restore := u.Kind == "driver" && restorePoints()
	switch {
	case restore:
		q.Lines = append(q.Lines, "A restore point is made first, and nothing is installed if that fails", "Device Manager can also roll a driver back")
	case u.Kind == "driver":
		q.Grave = true
		q.Lines = append(q.Lines, "This PC keeps no restore points", "The only way back is Roll back driver in Device Manager, which not every driver has")
	default:
		q.Lines = append(q.Lines, u.Back)
	}
	if u.Size >= 300<<20 {
		q.Lines = append(q.Lines, "Up to "+sizeWords(u.Size)+" from Microsoft. That is large, so it waits for a connection you pick")
	} else if u.Size > 0 {
		q.Lines = append(q.Lines, "Up to "+sizeWords(u.Size)+" from Microsoft")
	}
	if u.Reboot {
		q.Lines = append(q.Lines, "The PC may need a restart. Duskgrass will not restart it")
	}
	if u.Eula {
		q.Lines = append(q.Lines, "Your yes also accepts its licence")
	}
	q.Lines = append(q.Lines, "Windows asks for administrator when it starts, which is after any game has closed")
	if _, err := shop.Install(u.ID, restore); err != nil {
		return q, nil, err
	}
	return q, func() error {
		raw, err := json.Marshal(windowsArgs{u.ID, u.Name, restore, u.Kind == "driver", h.keeps("history")})
		if err != nil {
			return err
		}
		return later.Add(queue.Item{Kind: "windows-update", Key: u.ID, Title: "Installing " + u.Name, Args: raw, Size: u.Size})
	}, nil
}

// windowsArgs is what an update keeps while it waits. The script is written afresh from it, and takes nothing but Windows' own ID.
type windowsArgs struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Restore bool   `json:"restore"`
	Driver  bool   `json:"driver"`
	Record  bool   `json:"record"` // the record of updates is on
}

func windowsUpdateLater(ctx context.Context, raw json.RawMessage, _ func(int64, int64)) (string, error) {
	var a windowsArgs
	if json.Unmarshal(raw, &a) != nil {
		return "", errors.New("That update could not be carried on")
	}
	script, err := shop.Install(a.ID, a.Restore)
	if err != nil {
		return "", err
	}
	var before []string
	var unread error
	if a.Driver {
		before, unread = driverPackages(ctx)
	}
	code, err := elevated(script)
	if err != nil {
		return "", err
	}
	note, err := shop.Installation(a.Name, code)
	if err != nil || !a.Record {
		return note, err
	}
	e := changelog.Event{Kind: "windows-update", Name: a.Name, Key: a.ID, NoWay: noWindowsBack}
	if a.Driver {
		e.Kind, e.NoWay = "driver", "Duskgrass could not tell which package came. Device Manager's Roll back driver may still work"
		if after, err := driverPackages(ctx); err == nil && unread == nil {
			came := slices.DeleteFunc(after, func(n string) bool { return slices.Contains(before, n) })
			if len(came) == 1 {
				e.Key, e.NoWay = came[0], ""
			}
		}
	}
	record(e)
	return note, nil
}

// elevated runs a script as administrator, after Windows' own question. It goes on the command line, so no file that
// another program could change is run with those rights. It is not stopped half way: that would leave the update half in.
func elevated(script string) (uint32, error) {
	raw := []byte{}
	for _, c := range utf16.Encode([]rune(script)) {
		raw = append(raw, byte(c), byte(c>>8))
	}
	args := "-NoProfile -NonInteractive -WindowStyle Hidden -EncodedCommand " + base64.StdEncoding.EncodeToString(raw)
	ownStarted.Store(args, true) // before it starts, so that the watch never meets it unannounced
	p, err := shellRun("runas", filepath.Join(whoAmI().WinDir, `System32\WindowsPowerShell\v1.0\powershell.exe`), args)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(p)
	var code uint32
	if _, err := windows.WaitForSingleObject(p, windows.INFINITE); err != nil {
		return 0, err
	}
	err = windows.GetExitCodeProcess(p, &code)
	return code, err
}

type gameUpdate struct {
	Name  string `json:"name"`
	State string `json:"state"`
}

// gameUpdates reads Steam's own notes. Steam offers no safe way to start an update from outside, so its page is opened.
func gameUpdates() (steam bool, out []gameUpdate) {
	out = []gameUpdate{}
	at := regStr(registry.CURRENT_USER, `Software\Valve\Steam`, "SteamPath")
	if at == "" {
		return false, out
	}
	for _, lib := range vdf(filepath.Join(filepath.Clean(at), `steamapps\libraryfolders.vdf`))["path"] {
		files, _ := filepath.Glob(filepath.Join(lib, `steamapps\appmanifest_*.acf`))
		for _, f := range files {
			m := vdf(f)
			flags, _ := strconv.ParseUint(first(m["StateFlags"]), 10, 64)
			if n, s := first(m["name"]), shop.GameState(flags); n != "" && s != "" {
				out = append(out, gameUpdate{n, s})
			}
		}
	}
	return true, out
}

// firmwareHere is the board's own firmware, as Windows noted it at start-up.
func firmwareHere() string {
	const at = `HARDWARE\DESCRIPTION\System\BIOS`
	v := regStr(registry.LOCAL_MACHINE, at, "BIOSVersion")
	if v == "" {
		return ""
	}
	return strings.TrimSpace(regStr(registry.LOCAL_MACHINE, at, "BaseBoardProduct") + " BIOS " + v + ", " + regStr(registry.LOCAL_MACHINE, at, "BIOSReleaseDate"))
}

func windowsUpdateRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /winupdates", func(w http.ResponseWriter, r *http.Request) {
		if !hidden(w) {
			u, err := windowsUpdates(r.Context())
			give(w, u, err)
		}
	})
	mux.HandleFunc("GET /otherupdates", func(w http.ResponseWriter, r *http.Request) {
		if !hidden(w) {
			steam, games := gameUpdates()
			give(w, map[string]any{"steam": steam, "games": games, "firmware": firmwareHere()}, nil)
		}
	})
	mux.HandleFunc("POST /otherupdates/steam", func(w http.ResponseWriter, r *http.Request) {
		give(w, true, open("steam://open/downloads"))
	})
	mux.HandleFunc("POST /winupdates/open", func(w http.ResponseWriter, r *http.Request) {
		give(w, true, open("ms-settings:windowsupdate"))
	})
}
