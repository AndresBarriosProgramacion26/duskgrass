//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"field/flow"
	"field/hosting"
	"field/yes"

	"golang.org/x/sys/windows"
)

/* Services of one's own (package hosting): on the server named in data\me\server.json, and syncing on this PC. Every
   change asks first. What the page or an AI sends is only "what where which", each from a fixed list. */

func hostingActions() []action {
	return []action{
		{id: "service", words: "set up or look after a service of the owner's own, on their server: a file cloud (files), syncing (sync), notes (notes), a media server (media), a photo library (photos) or LibreOffice as a Linux program shown in a window (office); syncing can also be on this PC. Name is three words: add, start, stop, backup, timed (back up every night), untimed, copy (copy the backups to this PC now), putback (put this PC's copy of the backups on the server), update or remove; then server or pc; then files, sync, notes, media, photos or office. It asks first", level: asks, plan: servicePlan},
		{id: "service-open", private: true, do: plain(openService)},
	}
}

/* ---------- on the server ---------- */

var hosted struct {
	sync.Mutex
	at   time.Time
	list []hosting.Status
	err  error
}

func onServer(script string, most time.Duration) (string, error) {
	set := serverSet()
	if set.Host == "" {
		return "", errors.New("No server is named in data\\me\\server.json")
	}
	return sshRun(set, script, most)
}

func hostedList(fresh bool) ([]hosting.Status, error) {
	hosted.Lock()
	defer hosted.Unlock()
	if !fresh && time.Since(hosted.at) < 20*time.Second {
		return hosted.list, hosted.err
	}
	x, _ := hosting.Script(hosting.List, "", "")
	out, err := onServer(x, 30*time.Second)
	l, bad := hosting.Read(out)
	if err != nil {
		bad = err
	}
	hosted.list, hosted.err, hosted.at = l, bad, time.Now()
	return l, bad
}

// serviceDo runs one script for one service and says how it went.
func serviceDo(op string, s hosting.Service, arg string) (string, error) {
	x, err := hosting.Script(op, s.ID, arg)
	if err != nil {
		return "", err
	}
	out, err := onServer(x, 30*time.Minute) // a first download can take long
	said, _, wrong := hosting.Outcome(s.Name, out)
	hosted.Lock()
	hosted.at = time.Time{}
	hosted.Unlock()
	if err != nil {
		return "", err
	}
	return said, wrong
}

func serverPlan(verb string, s hosting.Service, arg string) (q yes.Question, run func() error, err error) {
	l, err := hostedList(true)
	if err != nil {
		return q, nil, err
	}
	i := slices.IndexFunc(l, func(x hosting.Status) bool { return x.ID == s.ID })
	if i < 0 {
		return q, nil, errUnknown
	}
	st := l[i]
	q.Title, q.Yes = "", ""
	where := hosting.Where(s.ID)
	if verb == "copy" || verb == "putback" {
		return copyPlan(verb, s, st)
	}
	switch verb {
	case hosting.Add:
		q = yes.Question{Title: "Add " + s.Name + " to your server?", Yes: "Add it", Lines: []string{s.About + " (" + s.Licence + ")",
			"The server downloads " + s.Download + " the first time",
			"It runs there in a container, as your account, with at most " + s.Memory + " of memory",
			"Only this PC reaches it, through your ssh. Nothing is opened to the internet",
			"It shares the server's memory and disk with whatever else runs there",
			"Its things are kept in " + where + " on the server", s.SignIn}}
		if st.State == "kept" {
			q.Lines = append(q.Lines, "What it kept from before is used again")
		}
	case hosting.Start:
		q = yes.Question{Title: "Start " + s.Name + " on your server?", Yes: "Start it"}
	case hosting.Stop:
		q = yes.Question{Title: "Stop " + s.Name + " on your server?", Yes: "Stop it", Lines: []string{"Nothing is deleted. Start brings it back"}}
	case hosting.Backup:
		q = yes.Question{Title: "Back up " + s.Name + "?", Yes: "Back it up", Lines: []string{"It stops for as long as that takes",
			"Only what changed since the last one takes new space",
			"The backup stays on the server, in " + where + "/backups. Copy it here as well, in case the server's disk fails"}}
		if s.ID == "media" {
			q.Lines = append(q.Lines, "Your films and music are not in it, only Media's own settings and lists")
		}
	case hosting.Timed:
		q = yes.Question{Title: "Back up " + s.Name + " every night?", Yes: "Every night", Lines: []string{
			"A line in your account's timer (crontab) on the server runs it around 3 in the night by its clock, with this PC off too",
			"The service stops for as long as that takes. Only what changed takes new space",
			"It keeps one for each of the last 7 days and 4 weeks, and takes older nightly ones away. Ones you make yourself stay",
			"Each new backup is also copied to this PC when both are on, and checked, so that it outlives the server",
			"The copies go into Documents, in Duskgrass server backups, and grow with what the service keeps",
			"Not over a phone's hotspot, unless it is one you picked for large things"}}
	case hosting.Untimed:
		q = yes.Question{Title: "Stop backing up " + s.Name + " every night?", Yes: "Stop it", Lines: []string{"The backups already made stay"}}
	case hosting.Restore:
		if !slices.Contains(st.Backups, arg) {
			return q, nil, errors.New("That backup is not there")
		}
		q = yes.Question{Title: "Put " + s.Name + " back as it was on " + backupWords(arg) + "?", Yes: "Put it back", Lines: []string{
			"What is there now is backed up first, so this can be taken back"}}
		if s.ID == "sync" {
			q.Lines = append(q.Lines, "Devices that sync with it can receive the older files, or report conflicts")
		}
	case hosting.Update:
		q = yes.Question{Title: "Update " + s.Name + "?", Yes: "Update it", Lines: []string{"It is backed up first",
			"If the new one does not start, the old one comes back with its data as it was", "The server may download " + s.Download}}
	case hosting.Remove:
		q = yes.Question{Title: "Remove " + s.Name + " from your server?", Yes: "Remove it", Lines: []string{
			"The service stops and goes. Everything it kept stays in " + where, "Adding it again uses that"}}
	case hosting.Delete:
		q = yes.Question{Title: "Delete everything " + s.Name + " kept?", Yes: "Delete it all", Grave: true, Lines: []string{
			"This deletes " + where + " on the server, " + sizeWords(st.Bytes) + ", with your files in it and its backups there",
			"It can't be undone. Backups already copied to this PC stay"}}
	case hosting.Reach:
		q = yes.Question{Title: "Let your devices sync with the server?", Yes: "Let them", Grave: false, Lines: []string{
			"Port 22000 on the server is opened. On a server with a public address, the whole internet can knock on it",
			"Docker opens it even where the server's firewall (ufw) would close it",
			"Syncthing only talks to devices you have approved, by their own keys. Its page stays closed to everyone else"}}
	case hosting.Unreach:
		q = yes.Question{Title: "Close syncing from outside?", Yes: "Close it", Lines: []string{"Your devices stop syncing with the server until it is opened again"}}
	case hosting.Fetch:
		if !slices.Contains(st.Backups, arg) {
			return q, nil, errors.New("That backup is not there")
		}
		q = yes.Question{Title: "Copy the backup of " + s.Name + " to this PC?", Yes: "Copy it", Lines: []string{"From " + backupWords(arg), "It goes into Documents, in Duskgrass server backups. It can be large"}}
	default:
		return q, nil, errUnknown
	}
	if _, err := hosting.Script(verb, s.ID, arg); err != nil {
		return q, nil, err
	}
	return q, func() error {
		jobs.start(q.Yes+": "+s.Name, "", onlyWords(func(ctx context.Context, _ func(int64, int64)) (string, error) {
			if verb == hosting.Fetch {
				return fetchBackup(ctx, s, arg)
			}
			if verb == hosting.Remove {
				closeTunnel(s.ID)
			}
			said, err := serviceDo(verb, s, arg)
			if err == nil && verb == hosting.Timed { // from now on Duskgrass looks whether the nights went well
				os.MkdirAll(filepath.Dir(nightlyMark()), 0o700)
				os.WriteFile(nightlyMark(), nil, 0o600)
				os.WriteFile(copyMark(s.ID), nil, 0o600)
			}
			if err == nil && verb == hosting.Untimed {
				os.Remove(copyMark(s.ID))
			}
			if err == nil && (verb == hosting.Timed || verb == hosting.Backup) && exists(copyMark(s.ID)) {
				go copyOff(s, false)
			}
			return said, err
		}))
		return nil
	}, nil
}

func backupWords(name string) string {
	t, err := time.ParseInLocation("20060102-150405", name[:min(len(name), 15)], time.UTC)
	if err != nil {
		return name
	}
	return t.Local().Format("2 January at 15:04")
}

/* ---------- whether the nights went well ---------- */

func nightlyMark() string { return data(filepath.Join("hosted", "nightly")) }

// nightlyLines are what waits for the person when a nightly backup did not happen, from the last reading of the server.
func nightlyLines() (l []flow.Item) {
	if !hosted.TryLock() { // a reading is under way; the next look at what waits has it
		return nil
	}
	defer hosted.Unlock()
	for _, x := range hosted.list {
		if s, ok := hosting.Find(x.ID); ok {
			if why := x.Trouble(time.Now()); why != "" {
				l = append(l, flow.Item{Kind: "offer", Title: "No good nightly backup of " + s.Name, Note: why, Area: "server"})
			}
		}
	}
	return append(l, copyLines(time.Now())...)
}

// lookAtNights reads the server and copies what is new, every half hour, once nightly backups were turned on from here, and does this PC's own
// daily one.
func (h *hub) lookAtNights() {
	for wait := 2 * time.Minute; ; wait = 30 * time.Minute {
		time.Sleep(wait)
		syncing.Lock()
		localSync().Daily(time.Now())
		syncing.Unlock()
		if exists(nightlyMark()) && serverSet().Host != "" {
			hostedList(true)
			copyAll()
			h.poke()
		}
	}
}

// serverCopiesDir is where backups from the server go: outside Duskgrass, so that removing Duskgrass leaves them.
func serverCopiesDir() (string, error) {
	if apart != "" {
		return data(filepath.Join("hosted", "copies")), nil
	}
	p, err := windows.KnownFolderPath(windows.FOLDERID_Documents, windows.KF_FLAG_CREATE)
	return filepath.Join(p, "Duskgrass server backups"), err
}

// fetchBackup writes one backup from the server into serverCopiesDir.
func fetchBackup(ctx context.Context, s hosting.Service, name string) (string, error) {
	set := serverSet()
	args, err := sshArgs(set)
	if err != nil {
		return "", err
	}
	x, err := hosting.Script(hosting.Fetch, s.ID, name)
	if err != nil {
		return "", err
	}
	exe, err := sshExe()
	if err != nil {
		return "", err
	}
	dir, err := serverCopiesDir()
	if err != nil {
		return "", errors.New("It could not be written here")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	to := filepath.Join(dir, s.ID+"-"+name)
	f, err := os.Create(to + ".part")
	if err != nil {
		return "", errors.New("It could not be written here")
	}
	defer os.Remove(to + ".part")
	ctx, stop := context.WithTimeout(ctx, 6*time.Hour)
	defer stop()
	c := exec.CommandContext(ctx, exe, args...)
	c.SysProcAttr = &windows.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	c.Stdin, c.Stdout = strings.NewReader(x+"\n"), f
	err = c.Run()
	size, _ := f.Seek(0, 1)
	head := make([]byte, 2)
	if _, e := f.ReadAt(head, 0); e != nil || head[0] != 0x1f || head[1] != 0x8b { // packed, or it is not a backup
		size = 0
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil || size == 0 || os.Rename(to+".part", to) != nil {
		return "", errors.New("The copy did not finish. Nothing was kept of it")
	}
	return "Copied to " + to, nil
}

/* ---------- the way in ---------- */

var tunnels = struct {
	sync.Mutex
	m map[string]*exec.Cmd
}{m: map[string]*exec.Cmd{}}

func answersOn(port int) bool {
	c, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), time.Second)
	if err == nil {
		c.Close()
	}
	return err == nil
}

// tunnel carries a service's port from the server to this PC, for as long as Duskgrass runs.
func tunnel(s hosting.Service) error {
	tunnels.Lock()
	defer tunnels.Unlock()
	if c := tunnels.m[s.ID]; c != nil {
		if answersOn(s.Port) {
			return nil
		}
		c.Process.Kill()
		delete(tunnels.m, s.ID)
	}
	if answersOn(s.Port) { // whatever it is, it must not be shown the password
		return errors.New("Another program on this PC is using port " + strconv.Itoa(s.Port))
	}
	set := serverSet()
	if _, err := sshArgs(set); err != nil {
		return err
	}
	exe, err := sshExe()
	if err != nil {
		return err
	}
	args := hosting.Tunnel(set.Host, s.Port)
	if set.Key != "" {
		args = append([]string{"-i", set.Key}, args...)
	}
	c := exec.Command(exe, args...)
	c.SysProcAttr = &windows.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if c.Start() != nil {
		return errors.New("The way to the server could not be opened")
	}
	gone := make(chan struct{})
	go func() { c.Wait(); close(gone) }()
	for i := 0; i < 60; i++ {
		select {
		case <-gone:
			return errors.New("The server did not let this PC through")
		case <-time.After(200 * time.Millisecond):
		}
		if answersOn(s.Port) {
			tunnels.m[s.ID] = c
			return nil
		}
	}
	c.Process.Kill()
	return errors.New("The server does not answer")
}

func closeTunnel(id string) {
	tunnels.Lock()
	defer tunnels.Unlock()
	if c := tunnels.m[id]; c != nil {
		c.Process.Kill()
		delete(tunnels.m, id)
	}
}

// openService opens a service's own page in the browser. Name is "where which".
func openService(name string) error {
	where, id, _ := strings.Cut(name, " ")
	s, ok := hosting.Find(id)
	if !ok {
		return errUnknown
	}
	port := s.Port
	switch {
	case where == "pc" && id == "sync":
		if !localSync().Running() {
			return errors.New("Syncing is not running on this PC")
		}
		port = hosting.LocalPort
	case where == "server":
		if err := tunnel(s); err != nil {
			return err
		}
	default:
		return errUnknown
	}
	url := "http://127.0.0.1:" + strconv.Itoa(port) + "/"
	if s.Desktop { // a program gets a window of its own, to switch to and close like any other
		for _, root := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles")} {
			if exe := filepath.Join(root, `Microsoft\Edge\Application\msedge.exe`); root != "" && exists(exe) {
				return run(exe, "--app="+url)
			}
		}
	}
	return open(url)
}

/* ---------- syncing on this PC ---------- */

func syncProgram() string {
	winget := filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "WinGet")
	if p := filepath.Join(winget, "Links", "syncthing.exe"); exists(p) {
		return p
	}
	// where Windows would not let it make the link
	if l, _ := filepath.Glob(filepath.Join(winget, "Packages", "Syncthing.Syncthing_*", "*", "syncthing.exe")); len(l) > 0 {
		return l[len(l)-1]
	}
	p, err := exec.LookPath("syncthing.exe")
	if err != nil || !filepath.IsAbs(p) {
		return ""
	}
	return p
}

func localSync() hosting.Local {
	return hosting.Local{Dir: data(filepath.Join("hosted", "sync")), Program: syncProgram(), Port: hosting.LocalPort}
}

var syncing sync.Mutex // one change to it at a time

func syncPackage(ctx context.Context, verb string) error {
	_, code, err := winget(ctx, verb, "--id", "Syncthing.Syncthing", "--exact", "--silent", "--accept-package-agreements")
	if err == nil && code != 0 && verb == "install" {
		err = errors.New("Windows' package manager could not install Syncthing")
	}
	return err
}

func pcPlan(verb string, s hosting.Service, arg string) (q yes.Question, run func() error, err error) {
	if s.ID != "sync" {
		return q, nil, errors.New("On this PC only syncing can be added yet. " + s.Name + " goes on your server")
	}
	l := localSync()
	if verb != hosting.Add && !l.Added() {
		return q, nil, errors.New("Syncing is not set up on this PC")
	}
	var work func(ctx context.Context) (string, error)
	restart := func(ctx context.Context, on bool) error {
		if !on {
			return nil
		}
		return l.Start(ctx)
	}
	switch verb {
	case hosting.Add, hosting.Start:
		q = yes.Question{Title: "Sync folders from this PC?", Yes: "Turn it on", Lines: []string{
			"Syncthing (MPL-2.0) runs while Duskgrass runs. No virtual machine and no account",
			"Nothing connects to it until you let your devices in"}}
		if l.Program == "" {
			q.Lines = append(q.Lines, "It is downloaded first with Windows' package manager, about 12 MB. Your yes accepts its licence")
		}
		work = func(ctx context.Context) (string, error) {
			if l.Program == "" {
				if err := syncPackage(ctx, "install"); err != nil {
					return "", err
				}
				if l.Program = syncProgram(); l.Program == "" {
					return "", errors.New("Syncthing was installed but its program was not found")
				}
				// so that remove-everything.ps1 takes out what Duskgrass put there, and only that
				os.MkdirAll(l.Dir, 0o700)
				os.WriteFile(filepath.Join(l.Dir, "installed"), nil, 0o600)
			}
			if err := l.Setup(ctx); err != nil {
				return "", err
			}
			if err := l.Mark(true, l.Reach()); err != nil {
				return "", err
			}
			return "Syncing is on", l.Start(ctx)
		}
	case hosting.Stop, hosting.Remove:
		q = yes.Question{Title: "Turn syncing off on this PC?", Yes: "Turn it off", Lines: []string{
			"Your folders and its settings stay. Turning it on again goes on where it was", "Syncthing itself stays in your programs"}}
		work = func(context.Context) (string, error) {
			l.Stop()
			return "Syncing is off", l.Mark(false, l.Reach() && verb == hosting.Stop)
		}
	case hosting.Delete:
		q = yes.Question{Title: "Forget syncing on this PC?", Yes: "Forget it", Grave: true, Lines: []string{
			"This deletes this PC's sync identity, its list of devices and folders, and their backups",
			"The folders themselves and the files in them stay", "It can't be undone"}}
		work = func(context.Context) (string, error) { l.Stop(); return "Syncing is forgotten", l.Delete() }
	case hosting.Reach, hosting.Unreach:
		on := verb == hosting.Reach
		q = yes.Question{Title: "Close syncing from other devices?", Yes: "Close it", Lines: []string{"Nothing connects to this PC for syncing until it is opened again"}}
		if on {
			q = yes.Question{Title: "Let devices on your network sync with this PC?", Yes: "Let them", Lines: []string{
				"Devices on the same network can find this PC and knock on port 22000. Only ones you approve get anything",
				"Nothing is announced on the internet or relayed through others", "Windows may ask whether to let Syncthing through its firewall"}}
		}
		work = func(ctx context.Context) (string, error) {
			was := l.On()
			l.Stop()
			if err := l.Mark(was, on); err != nil {
				return "", err
			}
			return map[bool]string{true: "Your devices can sync with this PC", false: "Syncing from outside is closed"}[on], restart(ctx, was)
		}
	case hosting.Backup:
		q = yes.Question{Title: "Back up this PC's sync settings?", Yes: "Back them up", Lines: []string{"Its identity, devices and folder list. Not the files in the folders"}}
		work = func(context.Context) (string, error) {
			_, err := l.Backup("", time.Now())
			return "Sync settings are backed up", err
		}
	case hosting.Timed, hosting.Untimed:
		on := verb == hosting.Timed
		q = yes.Question{Title: "Stop the daily backup of this PC's sync settings?", Yes: "Stop it", Lines: []string{"The backups already made stay"}}
		if on {
			q = yes.Question{Title: "Back up this PC's sync settings every day?", Yes: "Every day", Lines: []string{
				"Its identity, devices and folder list, while Duskgrass runs. Not the files in the folders", "The newest 7 daily ones are kept"}}
		}
		work = func(context.Context) (string, error) {
			if err := l.SetTimed(on); err != nil {
				return "", err
			}
			if !on {
				return "No more daily backups", nil
			}
			return "Sync settings are backed up every day", l.Daily(time.Now())
		}
	case hosting.Restore:
		if !slices.Contains(l.Backups(), arg) {
			return q, nil, errors.New("That backup is not there")
		}
		q = yes.Question{Title: "Put the sync settings back as they were?", Yes: "Put them back", Lines: []string{"What is there now is backed up first, so this can be taken back"}}
		work = func(ctx context.Context) (string, error) {
			was := l.On()
			l.Stop()
			if err := l.Restore(arg, time.Now()); err != nil {
				restart(ctx, was)
				return "", err
			}
			return "Sync settings are back", restart(ctx, was)
		}
	case hosting.Update:
		q = yes.Question{Title: "Update Syncthing?", Yes: "Update it", Lines: []string{"Its settings are backed up first", "Windows' package manager downloads the newer one, about 12 MB"}}
		work = func(ctx context.Context) (string, error) {
			if _, err := l.Backup("before-update", time.Now()); err != nil {
				return "", err
			}
			was := l.On()
			l.Stop()
			err := syncPackage(ctx, "upgrade")
			l.Program = syncProgram()
			if e := restart(ctx, was); e != nil {
				return "", e
			}
			return "Syncthing is up to date", err
		}
	default:
		return q, nil, errUnknown
	}
	return q, func() error {
		jobs.start(q.Yes+": syncing", "", onlyWords(func(ctx context.Context, _ func(int64, int64)) (string, error) {
			syncing.Lock()
			defer syncing.Unlock()
			return work(ctx)
		}))
		return nil
	}, nil
}

// servicePlan takes "verb where which", and for a backup its name.
func servicePlan(_ *hub, name string) (q yes.Question, run func() error, err error) {
	f := strings.Fields(name)
	if len(f) < 3 || len(f) > 4 {
		return q, nil, errUnknown
	}
	s, ok := hosting.Find(f[2])
	if !ok {
		return q, nil, errUnknown
	}
	arg := ""
	if len(f) == 4 {
		arg = f[3]
	}
	switch f[1] {
	case "server":
		return serverPlan(f[0], s, arg)
	case "pc":
		return pcPlan(f[0], s, arg)
	}
	return q, nil, errUnknown
}

// stopHosting ends what Duskgrass started for this: syncing on this PC and the ways to the server.
func stopHosting() {
	for _, s := range hosting.Catalog {
		closeTunnel(s.ID)
	}
	if l := localSync(); apart == "" && l.Added() { // a test copy must not end the real one
		l.Stop()
	}
}

func (h *hub) hostingRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	if apart == "" {
		go h.lookAtNights()
	}
	if l := localSync(); apart == "" && l.On() && l.Program != "" {
		go func() {
			syncing.Lock()
			defer syncing.Unlock()
			ctx, stop := context.WithTimeout(context.Background(), time.Minute)
			defer stop()
			l.Start(ctx)
		}()
	}
	mux.HandleFunc("GET /services", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		l := localSync()
		backups := l.Backups()
		v := map[string]any{"catalog": []any{}, "pc": map[string]any{"added": l.Added(), "on": l.Running(), "reach": l.Reach(), "timed": l.Timed(), "backups": backups[:min(len(backups), 10)]}}
		var cat []any
		for _, s := range hosting.Catalog {
			cat = append(cat, map[string]any{"id": s.ID, "name": s.Name, "about": s.About, "sync": s.Sync != 0, "password": s.HasPassword()})
		}
		v["catalog"] = cat
		copies := map[string]any{}
		for _, s := range hosting.Catalog {
			copies[s.ID] = copyView(s.ID)
		}
		v["copies"] = copies
		if serverSet().Host != "" {
			list, err := hostedList(false)
			v["server"] = list
			if err != nil {
				v["why"] = err.Error()
			}
		}
		give(w, v, nil)
	})
	// the sign-in password, shown when asked and kept out of every log
	mux.HandleFunc("POST /services/password", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		var b struct{ Where, ID string }
		if r.Header.Get("X-Field") != "1" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 512)).Decode(&b) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		s, ok := hosting.Find(b.ID)
		var pass string
		var err error = errUnknown
		switch {
		case ok && b.Where == "pc" && b.ID == "sync":
			pass, err = localSync().Password(), nil
		case ok && b.Where == "server":
			var x, out string
			if x, err = hosting.Script(hosting.Password, s.ID, ""); err == nil {
				if out, err = onServer(x, 30*time.Second); err == nil {
					_, pass, err = hosting.Outcome(s.Name, out)
				}
			}
		}
		give(w, map[string]string{"password": pass}, err)
	})
}
