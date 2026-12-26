package hosting

// Syncing on this PC, with Syncthing's own program and no container, so that no virtual machine is needed. Duskgrass
// starts it and stops it with itself. It listens to this PC only until devices are let in.

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Local is Syncthing on this PC. Dir is Duskgrass's own folder for it; the folders being synced are wherever the person
// chose them, and nothing here touches those.
type Local struct {
	Dir     string
	Program string
	Port    int // of its own page, on this PC only
}

// ended is closed when the program started for that folder has exited, not only stopped answering.
var ended sync.Map

// LocalPort is Syncthing's own usual one.
const LocalPort = 8384

func (l Local) home() string       { return filepath.Join(l.Dir, "home") }
func (l Local) config() string     { return filepath.Join(l.home(), "config.xml") }
func (l Local) flag(n string) bool { _, err := os.Stat(filepath.Join(l.Dir, n)); return err == nil }

// Added says whether it was set up here, On whether it should run, Reach whether other devices may connect.
func (l Local) Added() bool { return l.flag("home/config.xml") }
func (l Local) On() bool    { return l.flag("on") }
func (l Local) Reach() bool { return l.flag("reach") }

func (l Local) set(name string, on bool) error {
	p := filepath.Join(l.Dir, name)
	if on {
		return os.WriteFile(p, nil, 0o600)
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Password is the one for its page.
func (l Local) Password() string {
	b, _ := os.ReadFile(filepath.Join(l.Dir, "password"))
	return strings.TrimSpace(string(b))
}

func (l Local) command(ctx context.Context, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, l.Program, args...)
	quiet(c)
	return c
}

// Setup makes its settings the first time, with a password nobody else knows.
func (l Local) Setup(ctx context.Context) error {
	if l.Added() {
		return nil
	}
	if err := os.MkdirAll(l.home(), 0o700); err != nil {
		return err
	}
	b := make([]byte, 12)
	rand.Read(b)
	pass := hex.EncodeToString(b)
	c := l.command(ctx, "generate", "--home="+l.home(), "--gui-user=duskgrass", "--gui-password=-", "--no-port-probing")
	c.Stdin = strings.NewReader(pass + "\n")
	if c.Run() != nil || !l.Added() {
		return errors.New("Syncing could not be set up")
	}
	if err := os.WriteFile(filepath.Join(l.Dir, "password"), []byte(pass), 0o600); err != nil {
		return err
	}
	return l.Guard()
}

// Guard writes the settings that decide who can reach it. It runs before every start, so that they hold.
func (l Local) Guard() error {
	b, err := os.ReadFile(l.config())
	if err != nil {
		return err
	}
	return os.WriteFile(l.config(), []byte(Guarded(string(b), l.Reach(), l.Port)), 0o600)
}

var options = regexp.MustCompile(`(?s)<options>.*?</options>`)

// Guarded is Syncthing's settings with this PC's rules in them. Nothing is ever announced to the internet, relayed
// through others or asked of the router. With reach, devices on the same network can find it and connect.
func Guarded(cfg string, reach bool, port int) string {
	yes := strconv.FormatBool(reach)
	listen := "tcp://127.0.0.1:22000"
	if reach {
		listen = "default"
	}
	cfg = options.ReplaceAllStringFunc(cfg, func(o string) string {
		body := strings.TrimSuffix(strings.TrimPrefix(o, "<options>"), "</options>")
		for _, k := range [][2]string{{"listenAddress", listen}, {"globalAnnounceEnabled", "false"}, {"localAnnounceEnabled", yes},
			{"relaysEnabled", "false"}, {"natEnabled", "false"}, {"urAccepted", "-1"}, {"crashReportingEnabled", "false"}, {"startBrowser", "false"}} {
			one := regexp.MustCompile(`[ \t]*<` + k[0] + `>[^<]*</` + k[0] + `>\n?`)
			body = one.ReplaceAllString(body, "")
			body = "\n        <" + k[0] + ">" + k[1] + "</" + k[0] + ">" + body
		}
		return "<options>" + body + "</options>"
	})
	return regexp.MustCompile(`(?s)(<gui [^>]*>.*?<address>)[^<]*(</address>)`).ReplaceAllString(cfg, "${1}127.0.0.1:"+strconv.Itoa(port)+"${2}")
}

func (l Local) apiKey() string {
	var c struct {
		Key string `xml:"gui>apikey"`
	}
	b, _ := os.ReadFile(l.config())
	xml.Unmarshal(b, &c)
	return c.Key
}

func (l Local) call(method, path string) bool {
	r, err := http.NewRequest(method, "http://127.0.0.1:"+strconv.Itoa(l.Port)+path, nil)
	if err != nil {
		return false
	}
	r.Header.Set("X-API-Key", l.apiKey())
	a, err := (&http.Client{Timeout: 3 * time.Second}).Do(r)
	if err != nil {
		return false
	}
	a.Body.Close()
	return a.StatusCode == 200
}

// Running is true only for ours: it answers to the key in our own settings.
func (l Local) Running() bool { return l.Added() && l.call("GET", "/rest/system/ping") }

// Start runs it and waits until it answers.
func (l Local) Start(ctx context.Context) error {
	if l.Running() {
		return nil
	}
	if err := l.Guard(); err != nil {
		return errors.New("Syncing is not set up")
	}
	// not tied to ctx: it goes on after this returns, until Stop
	c := exec.Command(l.Program, "serve", "--home="+l.home(), "--no-browser", "--no-upgrade", "--no-restart", "--no-port-probing", "--log-file="+filepath.Join(l.Dir, "log.txt"), "--log-max-old-files=1")
	quiet(c)
	// its own settings decide these; a variable set on the PC must not
	c.Env = slices.DeleteFunc(os.Environ(), func(v string) bool {
		return strings.HasPrefix(strings.ToUpper(v), "ST") && strings.Contains(v, "=") && stVar(v)
	})
	if err := c.Start(); err != nil {
		return errors.New("Syncthing could not start")
	}
	done := make(chan struct{})
	ended.Store(l.Dir, done)
	go func() { c.Wait(); close(done) }()
	for i := 0; i < 120; i++ {
		if l.Running() {
			return nil
		}
		select {
		case <-done:
			return errors.New("Syncthing stopped as it started. Is another one already running?")
		case <-ctx.Done():
			c.Process.Kill()
			return ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
	c.Process.Kill()
	return errors.New("Syncthing did not answer")
}

func stVar(v string) bool {
	name, _, _ := strings.Cut(strings.ToUpper(v), "=")
	return slices.Contains([]string{"STGUIADDRESS", "STGUIAPIKEY", "STHOMEDIR", "STCONFDIR", "STDATADIR"}, name)
}

// Stop asks it to end and waits until it has.
func (l Local) Stop() {
	if !l.Running() {
		return
	}
	l.call("POST", "/rest/system/shutdown")
	for i := 0; i < 40 && l.Running(); i++ {
		time.Sleep(250 * time.Millisecond)
	}
	// it lets go of its files a moment after it has stopped answering
	if done, ok := ended.Load(l.Dir); ok {
		select {
		case <-done.(chan struct{}):
		case <-time.After(10 * time.Second):
		}
	}
}

// what a backup holds: who this device is and what it syncs with whom. Its index is made again from the folders.
var kept = []string{"home/config.xml", "home/cert.pem", "home/key.pem", "password"}

// Backup writes its settings and identity into a new file under Dir\backups and gives its name.
func (l Local) Backup(label string, now time.Time) (string, error) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, n := range kept {
		f, err := os.ReadFile(filepath.Join(l.Dir, filepath.FromSlash(n)))
		if err != nil {
			return "", errors.New("Syncing is not set up")
		}
		w, err := z.Create(n)
		if err != nil {
			return "", err
		}
		w.Write(f)
	}
	if err := z.Close(); err != nil {
		return "", err
	}
	dir := filepath.Join(l.Dir, "backups")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	stamp := now.Format("20060102-150405")
	if label != "" {
		stamp += "-" + label
	}
	for i := 1; i < 10; i++ {
		name := stamp + ".zip"
		if i > 1 {
			name = stamp + "-" + strconv.Itoa(i) + ".zip"
		}
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.Write(b.Bytes())
		if e := f.Close(); err == nil {
			err = e
		}
		return name, err
	}
	return "", errors.New("There are too many backups from this second")
}

var localBackup = regexp.MustCompile(`^\d{8}-\d{6}(-before-(update|restore)|-timed)?(-\d)?\.zip$`)

// Timed says whether its settings are backed up every day.
func (l Local) Timed() bool { return l.flag("timed") }

// SetTimed turns that on or off.
func (l Local) SetTimed(on bool) error { return l.set("timed", on) }

// Daily makes the day's backup when one is due, and keeps the newest seven of those. Others are never taken away.
func (l Local) Daily(now time.Time) error {
	if !l.Timed() || !l.Added() {
		return nil
	}
	var mine []string
	for _, n := range l.Backups() {
		if strings.Contains(n, "-timed") {
			mine = append(mine, n)
		}
	}
	if len(mine) > 0 {
		if t, err := time.ParseInLocation("20060102-150405", mine[0][:15], now.Location()); err == nil && now.Sub(t) < 24*time.Hour {
			return nil
		}
	}
	name, err := l.Backup("timed", now)
	if err != nil {
		return err
	}
	for i, n := range append([]string{name}, mine...) {
		if i >= 7 {
			os.Remove(filepath.Join(l.Dir, "backups", n))
		}
	}
	return nil
}

// Backups are the names, newest first.
func (l Local) Backups() []string {
	es, _ := os.ReadDir(filepath.Join(l.Dir, "backups"))
	n := []string{}
	for _, e := range es {
		if localBackup.MatchString(e.Name()) {
			n = append(n, e.Name())
		}
	}
	slices.Sort(n)
	slices.Reverse(n)
	return n
}

// Restore puts a backup back, after keeping what is there now. It must be stopped.
func (l Local) Restore(name string, now time.Time) error {
	if !localBackup.MatchString(name) {
		return errors.New("That backup is not there")
	}
	z, err := zip.OpenReader(filepath.Join(l.Dir, "backups", name))
	if err != nil {
		return errors.New("That backup can't be read. Nothing was changed")
	}
	defer z.Close()
	files := map[string][]byte{}
	for _, f := range z.File { // only the names this writes, whatever else the file says
		if slices.Contains(kept, f.Name) && f.UncompressedSize64 < 4<<20 {
			r, err := f.Open()
			if err != nil {
				break
			}
			b, err := io.ReadAll(io.LimitReader(r, 4<<20))
			r.Close()
			if err == nil {
				files[f.Name] = b
			}
		}
	}
	if len(files) != len(kept) {
		return errors.New("That backup can't be read. Nothing was changed")
	}
	if l.Added() {
		if _, err := l.Backup("before-restore", now); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(l.home(), 0o700); err != nil {
		return err
	}
	for n, b := range files {
		if err := os.WriteFile(filepath.Join(l.Dir, filepath.FromSlash(n)), b, 0o600); err != nil {
			return err
		}
	}
	return nil
}

// Mark keeps whether it should run and whether devices may connect.
func (l Local) Mark(on, reach bool) error {
	if err := l.set("on", on); err != nil {
		return err
	}
	return l.set("reach", reach)
}

// Delete takes away its settings, identity and backups. The synced folders stay.
func (l Local) Delete() error {
	for _, n := range []string{"home", "backups", "password", "on", "reach", "timed", "log.txt", "log.old.txt"} {
		if err := os.RemoveAll(filepath.Join(l.Dir, n)); err != nil {
			return err
		}
	}
	return nil
}
