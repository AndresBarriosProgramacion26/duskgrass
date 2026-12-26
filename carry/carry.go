// Package carry makes one encrypted copy of what Duskgrass remembers, and brings it back, on this PC or another.
//
// A copy is a zip of the files listed here, encrypted as a whole with age (filippo.io/age) under the person's passphrase.
// Nothing is restored while Duskgrass runs: the files wait beside the data, and go in at the next start, before anything
// has read it. What was there before is set aside, so a restore can be undone.
package carry

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"filippo.io/age"
)

// Kind says what a file in the data folder is to a copy.
type Kind int

const (
	Not    Kind = iota // never in a copy: caches, keys of one run, and how this Windows was before a change
	Memory             // what Duskgrass remembers; goes to any PC
	Here               // names programs and files of one PC: put back only on the PC it came from, and never removed
)

// The files remembered by name. A file Duskgrass starts to write gets a line here or in passing, and a test sees to it.
var memory = []string{
	"settings.json", "day.json", "digital-map.json", "layouts.json", "quiet.json", "copies.json",
	"learned.json", "log.jsonl", "log-old.jsonl", "year.json", "earlier.json", "changes.json", "health.json", "ai-spent.json", "ai.log",
	"signature.png", "browser-inside.json", "notices.json", "dictate-words.txt",
	"nowait", "world.json",
	"browser-history.json", "browser-tabs.json", "browser-favourites.json", "browser-blocking.json", "sites.json",
	"rules.json", "lists.jsonl", "lists-told.txt", "habits.json",
	"profile.json",
}

var here = []string{"me/claude.json", "me/server.json"}

// passing are the files that are left out, with the reason. A trailing slash is a whole folder.
var passing = map[string]string{
	"away.jsonl":         "the way back for files just moved on this PC",
	"lighter.json":       "how this Windows was before parts of it were switched off",
	"starts.json":        "how this Windows was before programs were kept from starting with it",
	"print-screen":       "whether Print Screen was given to Duskgrass in this Windows",
	"tune.json":          "how this Windows' own settings were before a change",
	"protection.json":    "how this Windows' protection was before a change",
	"taskbar.txt":        "how this Windows' taskbar was",
	"breaks.txt":         "starts that broke",
	"plug.json":          "the key of one run",
	"port":               "the local address the pages were last served at",
	"programs-seen.json": "the names of programs that have been on this PC",
	"browser-agent.json": "the key of one run",
	"downloads.json":     "downloads half done on this PC",
	"models.json":        "downloads half done on this PC",
	"models/":            "can be downloaded again",
	"browser/":           "sign-ins and saved passwords, locked by Windows to this account",
	"webview/":           "the window's own cache",
	"sheet/":             "working files",
	"history/":           "what was changed on this PC, for taking it back here",
	"kept/":              "copies of this PC's programs' settings",
	"versions/":          "earlier copies of files on this PC",
	"skills/":            "copies of what other tools on this PC hold; added again from there",
	"details/":           "can be looked up again",
	"world/":             "what the world's feeds last said; read again",
	"queue.json":         "downloads and updates waiting on this PC",
	"netsafe.json":       "how this Windows' network was before a change",
	"shared.json":        "what was last shared about this PC",
	"speech/":            "can be downloaded again",
	"speech.json":        "downloads half done on this PC",
	"hear/":              "the speech engine, unpacked again from the program",
	"hosted/":            "copies from the person's own server, and files being synced to this PC",
	"nearby-known.json":  "the devices this PC has been paired with",
	"faults.json":        "what was not working on this PC, and since when",
	"cleared.json":       "notifications cleared on this PC, kept a week for seeing them here",
	"decoys.json":        "where the decoy files on this PC are",
	"claude-box/":        "working files",
	"said.txt":           "a test's",
	"start-trace.txt":    "a test's",
	"winkey.txt":         "a test's",
	"browse-try.txt":     "a test's",
	"open-next":          "a file on its way to the window",
}

// Class says what the file at this place below the data folder is. The place is written with forward slashes.
func Class(rel string) Kind {
	if !safe(rel) {
		return Not
	}
	low := strings.ToLower(rel)
	if slices.Contains(here, low) {
		return Here
	}
	if slices.Contains(memory, low) {
		return Memory
	}
	p := strings.Split(low, "/")
	switch {
	case p[0] == "me" && (len(p) == 2 || len(p) == 3 && p[1] == "parts"):
		name, ext := p[len(p)-1], path.Ext(low)
		stem := strings.TrimSuffix(name, ext)
		if strings.HasSuffix(stem, "test") { // a test copy keeps its own lists beside the real ones
			return Not
		}
		if ext == ".json" || ext == ".jsonl" || len(p) == 2 && (ext == ".md" || ext == ".txt") {
			return Memory
		}
	case p[0] == "claude" && len(p) == 3 && p[2] == "job.json":
		return Memory
	case p[0] == "claude" && len(p) > 3 && p[2] == "work": // what a job was given and what it made
		return Memory
	}
	return Not
}

// safe refuses any name that could land outside the folder, or that Windows would read as another name.
func safe(rel string) bool {
	if rel == "" || len(rel) > 400 || !utf8.ValidString(rel) || strings.ContainsAny(rel, `\:*?"<>|`) || !fs.ValidPath(rel) {
		return false
	}
	for _, p := range strings.Split(rel, "/") {
		if strings.TrimRight(p, ". ") != p || strings.ContainsFunc(p, func(r rune) bool { return r < 32 }) {
			return false
		}
		switch stem, _, _ := strings.Cut(strings.ToUpper(p), "."); stem {
		case "CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "LPT1", "LPT2", "LPT3":
			return false
		}
	}
	return true
}

// Limits: a copy that could be saved can always be brought back.
const (
	mostFile  = 64 << 20
	mostAll   = 256 << 20
	mostFiles = 5000
	shortest  = 8 // letters in a passphrase
	manifest  = "duskgrass-copy.json"
	ending    = ".duskgrass"
)

// End is the ending of a copy's file name.
const End = ending

var (
	ErrShort = fmt.Errorf("The passphrase needs %d letters or more", shortest)
	ErrWrong = errors.New("That passphrase does not open this copy")
	ErrBad   = errors.New("This copy is damaged, or is not a Duskgrass copy. Nothing was changed")
	ErrNone  = errors.New("Duskgrass has nothing to copy yet")
	ErrNewer = errors.New("This copy was made by a newer Duskgrass. Update Duskgrass first")
)

// Info is what a copy says about itself. It is inside the encryption.
type Info struct {
	Version int               `json:"version"`
	Made    time.Time         `json:"made"`
	Machine string            `json:"machine"`
	Files   map[string]string `json:"files"` // place to SHA-256
	Left    []string          `json:"left"`  // too large to take, so a restore leaves them where they are
}

// Report is what a save did.
type Report struct {
	File  string   `json:"file"`
	Files int      `json:"files"`
	Bytes int64    `json:"bytes"` // of what is inside
	Left  []string `json:"left"`  // too large to take
}

// present lists the files of the given kinds that are in dir now. Links are never followed.
func present(dir string, want func(Kind) bool) (l []string, err error) {
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == dir && errors.Is(err, fs.ErrNotExist) {
				return fs.SkipAll
			}
			return err
		}
		if p == dir {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if top, _, _ := strings.Cut(rel, "/"); top != "me" && top != "claude" {
				return fs.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() && want(Class(rel)) {
			l = append(l, rel)
		}
		return nil
	})
	slices.Sort(l)
	return l, err
}

// Save writes a copy of dir to file, which must not be there yet, and then reads it back to see that it opens and that
// every file in it is whole. A copy that fails that is removed.
func Save(dir, file, passphrase, machine string, now time.Time) (r Report, err error) {
	if utf8.RuneCountInString(passphrase) < shortest {
		return r, ErrShort
	}
	names, err := present(dir, func(k Kind) bool { return k != Not })
	if err != nil {
		return r, fmt.Errorf("The data folder can't be read: %w", err)
	}
	if len(names) == 0 {
		return r, ErrNone
	}
	lock, err := age.NewScryptRecipient(passphrase)
	if err != nil {
		return r, err
	}
	lock.SetWorkFactor(workFactor)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return r, fmt.Errorf("That folder can't be made: %w", err)
	}
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return r, fmt.Errorf("The copy can't be written there: %w", err)
	}
	defer func() {
		f.Close()
		if err != nil {
			os.Remove(file)
		}
	}()
	enc, err := age.Encrypt(f, lock)
	if err != nil {
		return r, err
	}
	z := zip.NewWriter(enc)
	info := Info{Version: 1, Made: now.UTC(), Machine: machine, Files: map[string]string{}}
	r = Report{File: file, Left: []string{}}
	for _, name := range names {
		b, err := readUpTo(filepath.Join(dir, filepath.FromSlash(name)), mostFile)
		if errors.Is(err, errLarge) || err == nil && r.Bytes+int64(len(b)) > mostAll {
			r.Left = append(r.Left, name)
			continue
		}
		if errors.Is(err, fs.ErrNotExist) {
			continue // gone since the list was made
		}
		if err != nil {
			return r, fmt.Errorf("%s can't be read: %w", name, err)
		}
		if len(info.Files) == mostFiles {
			r.Left = append(r.Left, name)
			continue
		}
		w, err := z.Create(name)
		if err != nil {
			return r, err
		}
		if _, err := w.Write(b); err != nil {
			return r, err
		}
		info.Files[name] = sum(b)
		r.Bytes += int64(len(b))
	}
	r.Files = len(info.Files)
	info.Left = r.Left
	said, err := json.Marshal(info)
	if err != nil {
		return r, err
	}
	w, err := z.Create(manifest)
	if err != nil {
		return r, err
	}
	if _, err := w.Write(said); err != nil {
		return r, err
	}
	if err := errors.Join(z.Close(), enc.Close(), f.Sync(), f.Close()); err != nil {
		return r, fmt.Errorf("The copy was not written whole: %w", err)
	}
	if _, err := Open(file, passphrase); err != nil {
		return r, fmt.Errorf("The copy did not read back, so it was removed: %w", err)
	}
	return r, nil
}

var workFactor = 17 // scrypt, 128 MB for a moment; a test lowers it

var errLarge = errors.New("too large")

func readUpTo(path string, most int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, most+1))
	if err == nil && int64(len(b)) > most {
		err = errLarge
	}
	return b, err
}

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

// Copy is an opened copy, held in memory: nothing unlocked is written to disk until it is restored.
type Copy struct {
	Info
	data map[string][]byte
}

// Open unlocks a copy and checks every file in it against its own list.
func Open(file, passphrase string) (*Copy, error) {
	key, err := age.NewScryptIdentity(passphrase)
	if err != nil {
		return nil, ErrWrong
	}
	key.SetMaxWorkFactor(18)
	f, err := os.Open(file)
	if err != nil {
		return nil, fmt.Errorf("That file can't be opened: %w", err)
	}
	defer f.Close()
	plain, err := age.Decrypt(f, key)
	var none *age.NoIdentityMatchError
	if errors.As(err, &none) {
		return nil, ErrWrong
	}
	if err != nil {
		return nil, ErrBad
	}
	const most = mostAll + 16<<20 // the zip's own lists
	b, err := io.ReadAll(io.LimitReader(plain, most+1))
	if err != nil || len(b) > most {
		return nil, ErrBad
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil || len(z.File) > mostFiles+1 {
		return nil, ErrBad
	}
	c := &Copy{data: map[string][]byte{}}
	var all int64
	for _, e := range z.File {
		r, err := e.Open()
		if err != nil {
			return nil, ErrBad
		}
		x, err := io.ReadAll(io.LimitReader(r, mostFile+1))
		r.Close()
		all += int64(len(x))
		if err != nil || len(x) > mostFile || all > most {
			return nil, ErrBad
		}
		if _, twice := c.data[e.Name]; twice {
			return nil, ErrBad
		}
		c.data[e.Name] = x
	}
	if json.Unmarshal(c.data[manifest], &c.Info) != nil || c.Version < 1 {
		return nil, ErrBad
	}
	delete(c.data, manifest)
	if c.Version > 1 {
		return nil, ErrNewer
	}
	if len(c.data) != len(c.Files) {
		return nil, ErrBad
	}
	seen := map[string]bool{}
	for name, x := range c.data {
		low := strings.ToLower(name)
		if Class(name) == Not || seen[low] || c.Files[name] != sum(x) {
			return nil, ErrBad
		}
		seen[low] = true
	}
	return c, nil
}
