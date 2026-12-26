//go:build windows

package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	changelog "field/history"
	"field/queue"
	"field/shop"
	"field/yes"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

/* What is installed, and how to install, update or remove a program. Windows' package manager (winget) finds and installs;
   a program's own remover takes it away, as in Windows' settings. Each of these runs only after a yes. */

// Installed is one program on this PC that can be removed.
type Installed struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Maker   string `json:"maker"`
	Version string `json:"version"`
	Size    int64  `json:"size"`           // 0 when it does not say
	Keep    string `json:"keep,omitempty"` // why it is not removed from here
	Open    bool   `json:"open"`           // the Start menu has it, so it can be opened by this name

	key     string // its name in Windows' list, or the family of a Store app
	root    registry.Key
	list    string
	command string
	quiet   string
	steam   bool
	dir     string // where it is installed, when Windows' list says
}

const uninstall = `Software\Microsoft\Windows\CurrentVersion\Uninstall`

func installedHere() []Installed {
	l, seen, can := []Installed{}, map[string]bool{}, map[string]bool{}
	for _, a := range installedApps() {
		can[strings.ToLower(a.name)] = true
	}
	add := func(p Installed) {
		h := fnv.New64a()
		fmt.Fprintf(h, "%x|%s|%s", p.root, p.list, p.key)
		p.ID, p.Open = fmt.Sprintf("#%x", h.Sum64()), can[strings.ToLower(p.Name)]
		if same := strings.ToLower(p.Name + "|" + p.Version); !seen[same] {
			seen[same] = true
			l = append(l, p)
		}
	}
	for _, d := range []struct {
		root registry.Key
		list string
	}{{registry.CURRENT_USER, uninstall}, {registry.LOCAL_MACHINE, uninstall}, {registry.LOCAL_MACHINE, `Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`}} {
		all, err := registry.OpenKey(d.root, d.list, registry.ENUMERATE_SUB_KEYS)
		if err != nil {
			continue
		}
		keys, _ := all.ReadSubKeyNames(-1)
		all.Close()
		for _, key := range keys {
			k, err := registry.OpenKey(d.root, d.list+`\`+key, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			text := func(n string) string { s, _, _ := k.GetStringValue(n); return strings.TrimSpace(s) }
			num := func(n string) uint64 { v, _, _ := k.GetIntegerValue(n); return v }
			p := Installed{Name: text("DisplayName"), Maker: text("Publisher"), Version: text("DisplayVersion"), Size: int64(num("EstimatedSize")) << 10, key: key, root: d.root, list: d.list, command: text("UninstallString"), quiet: text("QuietUninstallString"), dir: text("InstallLocation")}
			hidden := num("SystemComponent") == 1 || text("ParentKeyName") != "" || num("NoRemove") == 1
			k.Close()
			if p.Name == "" || hidden || p.command == "" && p.quiet == "" && !shop.IsMSI(key) {
				continue
			}
			p.Keep = shop.Keep(p.Name, p.Maker)
			if game, ok := strings.CutPrefix(key, "Steam App "); ok {
				p.steam = true
				for _, g := range games() {
					if g.ID == game {
						p.Size = int64(g.Size)
					}
				}
			}
			if exe, _ := shop.Split(p.command); exe != "" && under(exe, filepath.Dir(here())) {
				p.Keep = "Part of Duskgrass"
			}
			add(p)
		}
	}
	for _, a := range installedApps() {
		if family, _, ok := strings.Cut(a.id, "!"); ok && shop.Family.MatchString(family) {
			add(Installed{Name: a.name, Maker: "From the Store", key: family, list: "store", Keep: shop.StoreKeep(family)})
		}
	}
	slices.SortStableFunc(l, func(a, b Installed) int { return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return l
}

func findInstalled(name string) (*Installed, error) {
	l, one := installedHere(), -1
	name = strings.TrimSpace(name)
	for i := range l {
		if l[i].ID == name || strings.EqualFold(l[i].Name, name) {
			return &l[i], nil
		}
		if len(name) > 2 && name[0] != '#' && strings.Contains(strings.ToLower(l[i].Name), strings.ToLower(name)) {
			if one >= 0 {
				return nil, errors.New("More than one program has that in its name. Choose it on the Programs page")
			}
			one = i
		}
	}
	if one < 0 {
		return nil, errors.New("No program with that name is installed")
	}
	return &l[one], nil
}

func (p *Installed) there() bool {
	if p.list == "store" {
		return slices.ContainsFunc(readApps(), func(a installed) bool { return strings.HasPrefix(a.id, p.key+"!") })
	}
	k, err := registry.OpenKey(p.root, p.list+`\`+p.key, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	k.Close()
	return true
}

func removePlan(_ *hub, name string) (q yes.Question, run func() error, err error) {
	p, err := findInstalled(name)
	if err != nil {
		return q, nil, err
	}
	if p.Keep != "" {
		return q, nil, errors.New(p.Name + " stays. " + p.Keep)
	}
	q = yes.Question{Title: "Remove " + p.Name + "?", Yes: "Remove it", Lines: []string{}, Grave: true}
	if p.Size > 0 {
		q.Lines = append(q.Lines, "It frees about "+sizeWords(p.Size))
		if p.steam {
			q.Lines = append(q.Lines, "To play it again, all of that has to be downloaded again")
		}
	}
	if p.list != "store" && p.quiet == "" && !shop.IsMSI(p.key) {
		q.Lines = append(q.Lines, "Its own remover opens and may ask you something")
	}
	if p.root == registry.LOCAL_MACHINE {
		q.Lines = append(q.Lines, "Windows may ask for permission")
	}
	if len(q.Lines) == 0 {
		q.Lines = append(q.Lines, "Its settings may go with it")
	}
	q.Lines = append(q.Lines, "Duskgrass can't bring it back: it would have to be installed again")
	return q, func() error {
		jobs.startAs("remove-program", 0, "Removing "+p.Name, "programs", onlyWords(func(ctx context.Context, done func(int64, int64)) (note string, err error) {
			duskgrassDid(p.Name, []string{"Program", "Store app", "Starts with Windows"}, func() error {
				note, err = p.remove(ctx, done)
				return err
			})
			return note, err
		}))
		return nil
	}, nil
}

func (p *Installed) remove(ctx context.Context, _ func(int64, int64)) (string, error) {
	defer forgetApps()
	var code uint32
	var err error
	switch {
	case p.list == "store":
		c := exec.CommandContext(ctx, filepath.Join(whoAmI().WinDir, `System32\WindowsPowerShell\v1.0\powershell.exe`), "-NoProfile", "-NonInteractive", "-Command",
			`$ErrorActionPreference='Stop'; Get-AppxPackage | Where-Object { $_.PackageFamilyName -eq $env:FIELD_FAMILY } | Remove-AppxPackage`)
		c.Env = append(os.Environ(), "FIELD_FAMILY="+p.key) // so that no name is ever part of a command
		c.SysProcAttr = &windows.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
		if c.Run() != nil {
			return "", errors.New(p.Name + " could not be removed")
		}
		return p.Name + " is removed", nil
	case shop.IsMSI(p.key):
		code, err = runAsNeeded(ctx, filepath.Join(whoAmI().WinDir, `System32\msiexec.exe`), "/x "+p.key+" /passive /norestart")
	default:
		exe, args := shop.Split(cmp.Or(p.quiet, p.command))
		exe, _ = registry.ExpandString(exe)
		if exe == "" || !filepath.IsAbs(exe) || !exists(exe) {
			return "", errors.New("The remover of " + p.Name + " was not found")
		}
		code, err = runAsNeeded(ctx, exe, args)
	}
	if err != nil {
		return "", err
	}
	// Many removers start a copy of themselves and end at once, so the list says when it is really gone.
	note, wrong := shop.Why(code)
	wait := 5 * time.Minute
	if wrong != "" {
		wait = 3 * time.Second
	}
	for end := time.Now().Add(wait); p.there(); {
		if time.Now().After(end) {
			return "", errors.New(p.Name + " is still installed. " + cmp.Or(wrong, "Its remover did not finish"))
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return p.Name + " is removed" + map[bool]string{true: ". " + note}[note != ""], nil
}

// runAsNeeded starts a program the way a double click does, so Windows asks for permission when it needs more rights, and waits for it.
func runAsNeeded(ctx context.Context, exe, args string) (uint32, error) {
	p, err := shellRun("open", exe, args)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(p)
	for {
		if s, _ := windows.WaitForSingleObject(p, 300); s == windows.WAIT_OBJECT_0 {
			var code uint32
			err := windows.GetExitCodeProcess(p, &code)
			return code, err
		}
		if ctx.Err() != nil { // it is left alone: stopping a remover half way breaks the program
			return 0, ctx.Err()
		}
	}
}

func forgetApps() {
	programsHere.Lock()
	programsHere.at = time.Time{}
	programsHere.Unlock()
}

/* ---------- finding and installing ---------- */

var errNoWinget = errors.New("Windows' package manager is not on this PC")

func winget(ctx context.Context, args ...string) (string, uint32, error) {
	exe := filepath.Join(os.Getenv("LOCALAPPDATA"), `Microsoft\WindowsApps\winget.exe`)
	if _, err := os.Lstat(exe); errors.Is(err, fs.ErrNotExist) {
		return "", 0, errNoWinget
	}
	c := exec.CommandContext(ctx, exe, append(args, "--source", "winget", "--accept-source-agreements", "--disable-interactivity")...)
	c.SysProcAttr = &windows.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	c.WaitDelay = 2 * time.Second
	var out bytes.Buffer
	c.Stdout = &out
	err := c.Run()
	if e, ok := err.(*exec.ExitError); ok {
		return out.String(), uint32(e.ExitCode()), nil
	}
	if err != nil {
		return "", 0, errors.New("Windows' package manager did not start")
	}
	return out.String(), 0, nil
}

// offered is what winget listed last. Only that can be installed from the page.
var offered struct {
	sync.Mutex
	rows map[string]shop.Row
}

func offer(rows []shop.Row) {
	offered.Lock()
	defer offered.Unlock()
	if offered.rows == nil || len(offered.rows) > 2000 {
		offered.rows = map[string]shop.Row{}
	}
	for _, r := range rows {
		offered.rows[r.ID] = r
	}
}

func wasOffered(id string) (shop.Row, bool) {
	offered.Lock()
	defer offered.Unlock()
	r, ok := offered.rows[id]
	return r, ok
}

func searchShop(ctx context.Context, q string) ([]shop.Row, error) {
	if q = strings.TrimSpace(q); len([]rune(q)) < 2 || len(q) > 100 || strings.HasPrefix(q, "-") {
		return []shop.Row{}, nil
	}
	ctx, stop := context.WithTimeout(ctx, 25*time.Second)
	defer stop()
	out, code, err := winget(ctx, "search", "--query", q, "--count", "30")
	if err != nil {
		return nil, err
	}
	rows := shop.Table(out)
	if len(rows) == 0 && code != 0 && code != 0x8A150014 {
		return nil, errors.New("The list of programs could not be read. The PC may be offline")
	}
	offer(rows)
	return rows, nil
}

// whole finds the full number of a program whose number did not fit in the table.
func whole(ctx context.Context, r shop.Row) (shop.Row, error) {
	if !r.Cut {
		return r, nil
	}
	if out, _, err := winget(ctx, "search", "--id", r.ID); err == nil {
		for _, x := range shop.Table(out) {
			if !x.Cut && strings.HasPrefix(x.ID, r.ID) && x.Version == r.Version {
				return x, nil
			}
		}
	}
	return r, errors.New("Its full name could not be read")
}

// choose finds the one program that somebody asked for in words, or none when it is not clear.
func choose(ctx context.Context, name string) (shop.Row, bool, error) {
	if r, ok := wasOffered(name); ok {
		return r, true, nil
	}
	rows, err := searchShop(ctx, name)
	if err != nil {
		return shop.Row{}, false, err
	}
	for _, same := range []func(shop.Row) bool{
		func(r shop.Row) bool { return strings.EqualFold(r.ID, name) || strings.EqualFold(r.Name, name) },
		func(r shop.Row) bool { return strings.EqualFold(r.More, "Moniker: "+name) },
	} {
		if i := slices.IndexFunc(rows, same); i >= 0 && !slices.ContainsFunc(rows[i+1:], same) {
			return rows[i], true, nil
		}
	}
	return shop.Row{}, len(rows) == 1, map[bool]error{true: errors.New("No program with that name was found")}[len(rows) == 0]
}

// newer is what winget last listed as having an update.
var newer struct {
	sync.Mutex
	rows []shop.Row
}

func updates(ctx context.Context) ([]shop.Row, error) {
	ctx, stop := context.WithTimeout(ctx, 60*time.Second)
	defer stop()
	out, code, err := winget(ctx, "upgrade")
	l := shop.Table(out)
	if _, wrong := shop.Why(code); err == nil && len(l) == 0 && wrong != "" && code != 0x8A150014 {
		err = errors.New("The updates could not be read. The PC may be offline")
	}
	if err != nil {
		return nil, err
	}
	newer.Lock()
	newer.rows = l
	newer.Unlock()
	return l, nil
}

func chooseUpdate(ctx context.Context, name string) (shop.Row, bool, error) {
	newer.Lock()
	l := newer.rows
	newer.Unlock()
	by := func(r shop.Row) bool { return r.ID == name }
	if i := slices.IndexFunc(l, by); i >= 0 {
		return l[i], true, nil
	}
	l, err := updates(ctx)
	if err != nil {
		return shop.Row{}, false, err
	}
	fits := []shop.Row{}
	for _, r := range l {
		if strings.EqualFold(r.ID, name) || strings.EqualFold(r.Name, name) {
			return r, true, nil
		}
		if len(name) > 2 && strings.Contains(strings.ToLower(r.Name), strings.ToLower(name)) {
			fits = append(fits, r)
		}
	}
	if len(fits) == 1 {
		return fits[0], true, nil
	}
	return shop.Row{}, false, errors.New(map[bool]string{true: "There is no update for that", false: "More than one program fits. Choose it under Updates"}[len(fits) == 0])
}

func getPlan(verb string) func(*hub, string) (yes.Question, func() error, error) {
	return func(h *hub, name string) (q yes.Question, run func() error, err error) {
		name = strings.TrimSpace(name)
		ctx, stop := context.WithTimeout(context.Background(), 40*time.Second)
		defer stop()
		find := choose
		if verb == "upgrade" {
			find = chooseUpdate
		}
		r, clear, err := find(ctx, name)
		if err != nil {
			return q, nil, err
		}
		if r.ID == "" {
			h.send("programs", map[string]string{"find": name})
			ask(wmShow)
			if clear {
				return q, nil, errors.New("Is this the one? Choose it to install it")
			}
			return q, nil, errors.New("More than one program fits. Choose the right one")
		}
		if r, err = whole(ctx, r); err != nil {
			return q, nil, err
		}
		out, code, err := winget(ctx, "show", "--id", r.ID, "--exact")
		if err != nil {
			return q, nil, err
		}
		if _, wrong := shop.Why(code); wrong != "" {
			return q, nil, errors.New(r.Name + " can't be installed. " + wrong)
		}
		a := shop.Show(out, r.ID)
		title := cmp.Or(a.Name, r.Name)
		q = yes.Question{Title: "Install " + title + "?", Yes: "Install it", Lines: []string{}}
		if verb == "upgrade" {
			q.Title, q.Yes = "Update "+title+"?", "Update it"
			q.Lines = append(q.Lines, "From "+r.Version+" to "+cmp.Or(r.More, a.Version), "Duskgrass can't put the older version back")
		}
		if a.Publisher != "" {
			q.Lines = append(q.Lines, "Made by "+a.Publisher+map[bool]string{true: ", version " + a.Version}[a.Version != "" && verb == "install"])
		}
		size, from := download(ctx, a.URL)
		switch {
		case size >= 300<<20:
			q.Lines = append(q.Lines, "It downloads "+sizeWords(size)+" from "+from, "That is large, so it waits for a connection you pick")
		case size > 0:
			q.Lines = append(q.Lines, "It downloads "+sizeWords(size)+" from "+from)
		case from != "":
			q.Lines = append(q.Lines, "It is downloaded from "+from+". It doesn't say how large it is")
		default:
			q.Lines = append(q.Lines, "How large the download is can't be known")
		}
		if verb == "install" {
			q.Lines = append(q.Lines, "Your yes also accepts its licence"+map[bool]string{true: ", " + a.License}[a.License != "" && len(a.License) < 60])
		}
		work := wingetArgs{Verb: verb, ID: r.ID, Version: a.Version, Title: title, Record: h.keeps("history")}
		if verb == "upgrade" {
			work.From = r.Version
			if work.Record {
				wayBack(ctx, &q, &work, a.Publisher)
			} else {
				q.Lines = append(q.Lines, "The record of updates is off, so Duskgrass can't take this back")
			}
		}
		doing := map[string]string{"install": "Installing ", "upgrade": "Updating "}[verb]
		return q, func() error {
			raw, err := json.Marshal(work)
			if err != nil {
				return err
			}
			return later.Add(queue.Item{Kind: "winget", Key: verb + " " + work.ID + " " + work.Version, Title: doing + title, Args: raw, Size: size})
		}, nil
	}
}

// wingetArgs is what an install or an update keeps while it waits its turn.
type wingetArgs struct {
	Verb    string `json:"verb"`
	ID      string `json:"id"`
	Version string `json:"version,omitempty"`
	Title   string `json:"title"`

	From     string   `json:"from,omitempty"`     // the version there now
	NoWay    string   `json:"noway,omitempty"`    // why there is no going back, or nothing
	Settings []string `json:"settings,omitempty"` // the folders to keep a copy of first
	Record   bool     `json:"record"`             // the record of updates is on
}

// wingetLater does it, when the queue says that it may: no game is up, and the connection will do.
func wingetLater(ctx context.Context, raw json.RawMessage, _ func(int64, int64)) (string, error) {
	var w wingetArgs
	if json.Unmarshal(raw, &w) != nil || w.Verb != "install" && w.Verb != "upgrade" {
		return "", errors.New("That install could not be carried on")
	}
	defer forgetApps()
	args := []string{w.Verb, "--id", w.ID, "--exact", "--silent", "--accept-package-agreements"}
	if w.Version != "" { // exactly what the question named
		args = append(args, "--version", w.Version)
	}
	kept, err := keepSettings(w)
	if err != nil {
		return "", err
	}
	_, code, err := winget(ctx, args...)
	if err != nil {
		return "", err
	}
	note, wrong := shop.Why(code)
	if wrong != "" {
		return "", errors.New(w.Title + ": " + wrong)
	}
	if w.Record && w.Verb == "upgrade" {
		record(changelog.Event{Kind: "program", Name: w.Title, Key: w.ID, From: w.From, To: w.Version, Touched: w.Settings, Kept: kept, NoWay: w.NoWay})
	}
	return w.Title + map[string]string{"install": " is installed", "upgrade": " is up to date"}[w.Verb] + map[bool]string{true: ". " + note}[note != ""], nil
}

// download asks the maker's server how large the installer is. Nothing of it is fetched.
func download(ctx context.Context, address string) (size int64, from string) {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" {
		return 0, ""
	}
	ctx, stop := context.WithTimeout(ctx, 8*time.Second)
	defer stop()
	for _, method := range []string{"HEAD", "GET"} { // some servers answer only the second, which asks for the first byte
		if size = askSize(ctx, method, address); size > 0 {
			break
		}
	}
	return size, u.Hostname()
}

func askSize(ctx context.Context, method, address string) int64 {
	ctx, stop := context.WithTimeout(ctx, 4*time.Second)
	defer stop()
	r, err := http.NewRequestWithContext(ctx, method, address, nil)
	if err != nil {
		return 0
	}
	r.Header.Set("User-Agent", "winget")
	r.Header.Set("Accept-Encoding", "identity")
	if method == "GET" {
		r.Header.Set("Range", "bytes=0-0")
	}
	c := http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error { // a mirror can be plain http; only a number is read from it
		if r.URL.Scheme != "https" && r.URL.Scheme != "http" || len(via) > 6 {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	a, err := c.Do(r)
	if err != nil {
		return 0
	}
	a.Body.Close()
	size := int64(0)
	switch a.StatusCode {
	case http.StatusOK:
		size = a.ContentLength
	case http.StatusPartialContent: // bytes 0-0/45000000
		_, all, _ := strings.Cut(a.Header.Get("Content-Range"), "/")
		size, _ = strconv.ParseInt(all, 10, 64)
	}
	if size <= 1<<16 { // less than that is a page, not a program
		return 0
	}
	return size
}

func programRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /programs", func(w http.ResponseWriter, r *http.Request) {
		if !hidden(w) {
			give(w, installedHere(), nil)
		}
	})
	mux.HandleFunc("GET /shop", func(w http.ResponseWriter, r *http.Request) {
		if !hidden(w) {
			l, err := searchShop(r.Context(), r.URL.Query().Get("q"))
			give(w, l, err)
		}
	})
	mux.HandleFunc("GET /updates", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		l, err := updates(r.Context())
		give(w, l, err)
	})
}
