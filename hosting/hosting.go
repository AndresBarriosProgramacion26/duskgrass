// Package hosting runs the person's own services: on their own server, as containers reached over the ssh they already
// use, and on this PC, without containers, for the one service that has its own program (local.go).
//
// Nothing here is reachable from the internet. A service answers on the server's own loopback address only, and this PC
// reaches it through an ssh tunnel. The one thing that can be opened, syncing with other devices, is opened only when
// asked for. Every script is made from this catalog and names that have passed a pattern: nothing typed goes into one.
package hosting

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Service is one thing that can be run.
type Service struct {
	ID, Name, About string
	Licence         string
	Image           string
	Port            int    // on the server's loopback address, and the same on this PC through the tunnel
	Inside          int    // in the container
	Memory          string // the most it may use
	Download        string // about how much is fetched the first time
	SignIn          string // how the first sign-in works
	Sync            int    // the port other devices sync through, closed until asked for; 0 when there is none
	Password        bool   // Duskgrass makes and shows the first password
	kept            string // the folders in a backup
	skip            string // what inside them is left out, because it is made again by itself
	entry, command  string // the program in the container and what it is told, when not the image's own
	mounts          []string
	env             []string
	Desktop         bool // a program with a window, shown as a web page; its image starts as root and steps down
}

// HasPassword says whether Duskgrass makes a sign-in password for it.
func (s Service) HasPassword() bool { return s.Password || s.Desktop }

// desktopCaps are what such an image needs to step down from root to the person's account, and all it gets.
const desktopCaps = "--cap-add CHOWN --cap-add SETUID --cap-add SETGID --cap-add DAC_OVERRIDE --cap-add FOWNER --shm-size 512m"

// Catalog is all that can be added. A test holds every entry to the rules above.
var Catalog = []Service{
	{ID: "files", Name: "Files", About: "Your own file cloud: browse, upload and share folders from a web page", Licence: "Apache-2.0, FileBrowser Quantum",
		Image: "docker.io/gtstef/filebrowser:stable", Port: 18401, Inside: 8080, Memory: "1g", Download: "about 210 MB", SignIn: "Sign in as admin with the password Duskgrass shows",
		Password: true, kept: "data files", mounts: []string{"data:/home/filebrowser/data", "cache:/home/filebrowser/cache", "files:/files"},
		env: []string{"FILEBROWSER_CONFIG=data/config.yaml", "FILEBROWSER_DATABASE_PATH=data/database.sqlite"}},
	{ID: "sync", Name: "Sync", About: "Keeps folders the same on your devices, with no company in between", Licence: "MPL-2.0, Syncthing",
		Image: "docker.io/syncthing/syncthing:2", Port: 18402, Inside: 8384, Memory: "1g", Download: "about 75 MB", SignIn: "Sign in as duskgrass with the password Duskgrass shows",
		Sync: 22000, Password: true, kept: "data files", mounts: []string{"data:/var/syncthing", "files:/var/syncthing/files"},
		env: []string{"STGUIADDRESS=0.0.0.0:8384", "STNOUPGRADE=1"}},
	{ID: "notes", Name: "Notes", About: "Short notes and a journal, written in Markdown", Licence: "MIT, Memos",
		Image: "docker.io/neosmemo/memos:stable", Port: 18403, Inside: 5230, Memory: "512m", Download: "about 135 MB", SignIn: "The first account made there is the owner's, so make it now",
		kept: "data", mounts: []string{"data:/var/opt/memos"}},
	{ID: "media", Name: "Media", About: "Your films, series and music, played in a web page or an app", Licence: "GPL-2.0, Jellyfin",
		Image: "docker.io/jellyfin/jellyfin:12", Port: 18404, Inside: 8096, Memory: "4g", Download: "about 2.5 GB", SignIn: "Its own first-time pages make your account, so go through them now",
		kept: "data", mounts: []string{"data:/config", "cache:/cache", "files:/media:ro"}},
	{ID: "photos", Name: "Photos", About: "Your pictures and videos, found by date, place and what is in them", Licence: "AGPL-3.0, PhotoPrism; its maker sells extra features",
		Image: "docker.io/photoprism/photoprism:latest", Port: 18406, Inside: 2342, Memory: "4g", Download: "about 1.1 GB", SignIn: "Sign in as admin with the password Duskgrass shows",
		Password: true, kept: "data files", skip: "--exclude /d/data/cache", mounts: []string{"data:/photoprism/storage", "files:/photoprism/originals"},
		env:   []string{"PHOTOPRISM_DATABASE_DRIVER=sqlite", "PHOTOPRISM_DISABLE_TLS=true", "HOME=/photoprism/storage"},
		entry: "/opt/photoprism/bin/photoprism", command: "start"},
	{ID: "office", Name: "Office", About: "LibreOffice, a Linux program running on your server and shown in a window here", Licence: "MPL-2.0, LibreOffice, packaged by linuxserver.io (GPL-3.0)",
		Image: "docker.io/linuxserver/libreoffice:latest", Port: 18405, Inside: 3000, Memory: "2g", Download: "about 900 MB, 3 GB unpacked",
		SignIn:  "Sign in as duskgrass with the password Duskgrass shows. Files in its Documents folder stay on the server; Files in the window's side panel brings one here or sends one there",
		Desktop: true, kept: "data files", mounts: []string{"data:/config", "files:/config/Documents"},
		env: []string{"HARDEN_DESKTOP=true", "RESTART_APP=true", "TITLE=Office", "SELKIES_FILE_TRANSFERS=upload,download",
			"SELKIES_UI_SIDEBAR_SHOW_FILES=true", "FILE_MANAGER_PATH=/config/Documents"}},
}

// Restic (BSD-2-Clause) keeps the backups. A fixed version, so that an old backup is read the way it was written.
const Restic = "docker.io/restic/restic:0.19.1"

// Find gives the service with that id.
func Find(id string) (Service, bool) {
	i := slices.IndexFunc(Catalog, func(s Service) bool { return s.ID == id })
	if i < 0 {
		return Service{}, false
	}
	return Catalog[i], true
}

// Where the person's things are on the server, as they would write it.
func Where(id string) string { return "~/duskgrass-services/" + id }

// a backup is named for when it was made, by UTC, why, and restic's own short id
var backupName = regexp.MustCompile(`^\d{8}-\d{6}-(manual|timed|update|restore)-[0-9a-f]{8}$`)

// BackupName says whether that is the name of a backup made here.
func BackupName(n string) bool { return backupName.MatchString(n) }

// The things a script can do.
const (
	List     = "list"
	Add      = "add"
	Start    = "start"
	Stop     = "stop"
	Remove   = "remove" // the service goes, what it kept stays
	Delete   = "delete" // what it kept goes too, only after Remove
	Backup   = "backup"
	Restore  = "restore"
	Update   = "update"
	Reach    = "reach"   // other devices may sync with it
	Unreach  = "unreach" // and not any more
	Fetch    = "fetch"   // one backup, as it is, to be written to a file here
	Password = "password"
	Timed    = "timed"   // back up every night
	Untimed  = "untimed" // and not any more
	Holds    = "store"   // what files the backups are made of
	Take     = "take"    // some of those files, as a tar
	PutBack  = "putback" // take in a copy that was given back
)

var errNot = errors.New("That can't be done with that service")

// Script is what the server's shell runs to do op. arg is a backup's name for Restore and Fetch, and empty otherwise.
func Script(op, id, arg string) (string, error) {
	if op == List {
		if id != "" || arg != "" {
			return "", errNot
		}
		var ids []string
		for _, s := range Catalog {
			ids = append(ids, s.ID)
		}
		return wrap(head + "for ID in " + strings.Join(ids, " ") + "; do one; done\nsay end\n"), nil
	}
	s, ok := Find(id)
	needs := op == Restore || op == Fetch || op == Take
	if !ok || needs != (arg != "") || op != Take && needs && !BackupName(arg) || op == Take && slices.ContainsFunc(strings.Split(arg, "\n"), func(n string) bool { return !storeName.MatchString(n) }) ||
		(op == Reach || op == Unreach) && s.Sync == 0 {
		return "", errNot
	}
	body, ok := map[string]string{Add: add, Start: start, Stop: stop, Remove: remove, Delete: deleteAll, Backup: backup,
		Restore: restore, Update: update, Reach: reach, Unreach: unreach, Fetch: fetch, Password: password, Timed: timed, Untimed: untimed,
		Holds: storeList, Take: take, PutBack: putBack}[op]
	if !ok {
		return "", errNot
	}
	v := func(k, val string) string { return k + "='" + val + "'\n" }
	mounts := ""
	for _, m := range s.mounts {
		sub, inside, _ := strings.Cut(m, ":")
		mounts += ` -v "$D/` + sub + `:` + inside + `"`
	}
	env := ""
	for _, e := range s.env {
		env += " -e '" + e + "'"
	}
	vars := v("ID", s.ID) + v("IMG", s.Image) + v("PORT", strconv.Itoa(s.Port)) + v("INSIDE", strconv.Itoa(s.Inside)) +
		v("MEM", s.Memory) + v("SYNC", strconv.Itoa(s.Sync)) + v("KEPT", s.kept) + v("BACKUP", arg) + v("SKIP", s.skip) +
		v("RESTIC", Restic) + v("MINFREE", "1048576")
	if s.Desktop {
		vars += v("DESK", "1") + v("CAPS", desktopCaps)
	} else {
		vars += v("DESK", "0") + v("CAPS", "")
	}
	entry, command := "", ""
	if s.entry != "" {
		entry, command = " --entrypoint '"+s.entry+"'", " '"+s.command+"'"
	}
	// the image's name is the last but for what the program in it is told
	made := "mounts() { run_with" + mounts + env + entry + " \"$@\"; }\nCOMMAND=" + strings.TrimSpace(command) + "\n"
	switch op {
	case Fetch, Take: // nothing but the file itself may come out
		return wrap(vars + head + made + "say() { :; }\npick\n" + body), nil
	case Timed: // what runs at night is written onto the server, whole, so that it needs nothing from this PC
		night := wrap(vars + head + made + timedRun)
		vars += v("MINUTE", strconv.Itoa(10*(1+slices.IndexFunc(Catalog, func(c Service) bool { return c.ID == id }))%60))
		return wrap(vars + head + made + "pick\nNIGHTLY=$(cat <<'DUSKGRASS_END'\n" + night + "DUSKGRASS_END\n)\n" + body), nil
	}
	return wrap(vars + head + made + "pick\n" + body), nil
}

// wrap makes the shell read the whole script before it runs any of it, so that a lost connection runs nothing by half
// and no program in it can read the rest of the script as its input.
func wrap(body string) string { return "all() {\n" + body + "}\nall </dev/null\n" }

// Status is one service as the server has it.
type Status struct {
	ID      string   `json:"id"`
	State   string   `json:"state"` // "none", "kept" (removed, its things are there), "running", "exited", "restarting"
	Bytes   int64    `json:"bytes"`
	Reach   bool     `json:"reach"`
	Backups []string `json:"backups"` // newest first
	Timed   bool     `json:"timed"`   // backed up every night
	Night   string   `json:"night"`   // how the last night went: "ok", "nopack", "nospace", "damaged" or "busy"; "new" before the first
	NightAt string   `json:"nightAt"` // and when, by UTC, as 20261224-031000
}

var (
	errEngine = errors.New("The server has neither Docker nor Podman, which services run in. Duskgrass does not install it by itself")
	errAccess = errors.New("Your account on the server may not use Docker or Podman")
	errOdd    = errors.New("The server answered with something Duskgrass doesn't understand")
)

// Trouble says what is wrong with a service's nightly backups, or nothing. Two days with none is trouble too: a timer
// that has stopped says nothing by itself.
func (s Status) Trouble(now time.Time) string {
	if !s.Timed {
		return ""
	}
	if why, bad := map[string]string{"nospace": "The server's disk is too full", "nopack": "It could not be written",
		"damaged": "The stored backups did not pass their check", "busy": "Something else was being done with it"}[s.Night]; bad {
		return why
	}
	if t, err := time.Parse("20060102-150405", s.NightAt); err == nil && now.Sub(t) > 48*time.Hour {
		return "There has been none for two days. Is the server's timer running?"
	}
	return ""
}

// Read takes a list apart.
func Read(out string) ([]Status, error) {
	var l []Status
	over := false
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || f[0] != "host" {
			continue
		}
		switch f[1] {
		case "noengine":
			return nil, errEngine
		case "noaccess":
			return nil, errAccess
		case "end":
			over = true
		case "svc":
			if _, ok := Find(at(f, 2)); !ok || len(f) < 7 {
				return nil, errOdd
			}
			kb, _ := strconv.ParseInt(f[4], 10, 64)
			l = append(l, Status{ID: f[2], State: f[3], Bytes: max(kb, 0) << 10, Reach: f[5] == "1", Timed: f[6] == "1", Night: at(f, 7), NightAt: at(f, 8), Backups: []string{}})
		case "backup":
			if len(l) > 0 && l[len(l)-1].ID == at(f, 2) && BackupName(at(f, 3)) {
				l[len(l)-1].Backups = append(l[len(l)-1].Backups, f[3])
			}
		}
	}
	if !over {
		return nil, errOdd
	}
	return l, nil
}

func at(f []string, i int) string {
	if i < len(f) {
		return f[i]
	}
	return ""
}

var password32 = regexp.MustCompile(`^[0-9a-f]{24}$`)

// Outcome reads what a script other than List said. pass is the sign-in password, when the script gave one.
func Outcome(name, out string) (said, pass string, err error) {
	last := ""
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || f[0] != "host" {
			continue
		}
		if f[1] == "password" {
			if password32.MatchString(at(f, 2)) {
				pass = f[2]
			}
			continue
		}
		last = f[1]
	}
	said, ok := map[string]string{
		"added": name + " is running", "started": name + " is running", "stopped": name + " is stopped",
		"removed": name + " is removed. What it kept is still on the server", "deleted": "Everything " + name + " kept is deleted",
		"backed": name + " is backed up", "restored": name + " is as it was in that backup", "updated": name + " is up to date",
		"current": name + " was already up to date", "reach": "Your devices can sync with it", "unreach": "Syncing from outside is closed",
		"shown": "", "putback": "The copy from this PC is on the server again", "timed": name + " is backed up every night", "untimed": name + " is no longer backed up every night",
	}[last]
	if ok {
		return said, pass, nil
	}
	why, ok := map[string]string{
		"noengine": errEngine.Error(), "noaccess": errAccess.Error(), "busy": "Something else is being done with " + name + " on the server",
		"exists": name + " is already there", "none": name + " is not on the server", "there": "Remove " + name + " first",
		"nodownload": "It could not be downloaded to the server", "nostart": name + " did not start. Its data is as it was",
		"rolledback": "The new " + name + " did not start, so the old one is back with its data as it was",
		"nobackup":   "That backup is not there", "nopack": "The backup could not be written. Is the server's disk full?",
		"badpack":    "That backup can't be put back: it can't be read, or the server's disk has no room for it. Nothing was changed",
		"nospace":    "The server's disk is too full for a backup. Nothing was changed",
		"hasbackups": "The server already has backups of " + name + ". Nothing was changed",
		"nocron":     "The server's timer (cron) is not there or can't be read. Nothing about it was changed",
	}[last]
	if ok {
		return "", pass, errors.New(why)
	}
	return "", pass, errOdd
}

// Tunnel are ssh's own arguments for reaching a service's port from this PC, and from this PC only.
func Tunnel(host string, port int) []string {
	p := strconv.Itoa(port)
	return []string{"-N", "-T", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes", "-o", "ConnectTimeout=8", "-o", "ExitOnForwardFailure=yes",
		"-o", "ForwardAgent=no", "-o", "ControlMaster=no", "-o", "ServerAliveInterval=30", "-L", "127.0.0.1:" + p + ":127.0.0.1:" + p, "--", host}
}
