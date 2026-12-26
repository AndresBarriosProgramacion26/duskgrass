package carry

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

/* A restore waits in restore-pending until the next start. Before it changes anything, what is there is set aside whole in
   before-restore, and a marker says so: a start that is cut off in the middle goes on from there, and never sets the half
   restored files aside as if they were the old ones. */

const (
	pending = "restore-pending"
	before  = "before-restore"
	planned = "plan.json" // written last, so a folder without it is half made and is dropped
	setDown = "set-aside" // the marker
)

type plan struct {
	Made  time.Time `json:"made"` // when the copy was made
	Files []string  `json:"files"`
	Leave []string  `json:"leave,omitempty"` // not in the copy because of their size: never removed
}

func write(dir, rel string, b []byte) error {
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(p+".new", b, 0o600); err != nil {
		return err
	}
	err := os.Rename(p+".new", p)
	if err != nil {
		os.Remove(p + ".new")
	}
	return err
}

// stage lays files out to go in at the next start.
func stage(dir string, made time.Time, files map[string][]byte, leave []string) error {
	at := filepath.Join(dir, pending)
	err := stageInto(at, made, files, leave)
	if err != nil {
		os.RemoveAll(at)
	}
	return err
}

// Stage makes the copy ready to go into dir at the next start. What names programs of one PC goes in only on that PC.
func (c *Copy) Stage(dir, machine string) error {
	files := map[string][]byte{}
	for name, b := range c.data {
		if Class(name) == Memory || Class(name) == Here && machine != "" && machine == c.Machine {
			files[name] = b
		}
	}
	return stage(dir, c.Made, files, c.Left)
}

func readPlan(at string) (p plan, err error) {
	b, err := os.ReadFile(filepath.Join(at, planned))
	if err != nil {
		return p, err
	}
	err = json.Unmarshal(b, &p)
	return p, err
}

func load(at string, names []string) (map[string][]byte, error) {
	m := map[string][]byte{}
	for _, name := range names {
		if Class(name) == Not {
			return nil, ErrBad
		}
		b, err := os.ReadFile(filepath.Join(at, "files", filepath.FromSlash(name)))
		if err != nil {
			return nil, err
		}
		m[name] = b
	}
	return m, nil
}

// put makes the remembered files of dir exactly these. A file that names programs of this PC is written but never removed.
func put(dir string, files map[string][]byte, leave []string) error {
	now, err := present(dir, func(k Kind) bool { return k == Memory })
	if err != nil {
		return err
	}
	keep := map[string]bool{}
	for _, name := range leave {
		keep[strings.ToLower(name)] = true
	}
	for name, b := range files {
		keep[strings.ToLower(name)] = true
		if err := write(dir, name, b); err != nil {
			return fmt.Errorf("%s can't be written: %w", name, err)
		}
	}
	for _, name := range now {
		if !keep[strings.ToLower(name)] {
			if err := os.Remove(filepath.Join(dir, filepath.FromSlash(name))); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("%s can't be removed: %w", name, err)
			}
		}
	}
	return nil
}

// Apply puts a waiting restore in place. It is called at start, before anything has read the data. It says whether it did
// anything. When a file can't be written, what was there is put back and the restore is dropped.
func Apply(dir string) (bool, error) {
	at, aside := filepath.Join(dir, pending), filepath.Join(dir, before)
	p, err := readPlan(at)
	if errors.Is(err, fs.ErrNotExist) {
		return false, os.RemoveAll(at)
	}
	drop := func(err error) (bool, error) {
		os.RemoveAll(at)
		return false, fmt.Errorf("The copy was not restored: %w", err)
	}
	if err != nil {
		return drop(err)
	}
	files, err := load(at, p.Files)
	if err != nil {
		return drop(err)
	}
	if _, err := os.Stat(filepath.Join(at, setDown)); err != nil {
		names, err := present(dir, func(k Kind) bool { return k != Not })
		if err != nil {
			return drop(err)
		}
		old := map[string][]byte{}
		for _, name := range names {
			if Class(name) == Here {
				if _, coming := files[name]; !coming {
					continue
				}
			}
			b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
			if err != nil {
				return drop(err)
			}
			old[name] = b
		}
		if err := stageInto(aside, time.Now(), old, nil); err != nil {
			return drop(err)
		}
		if err := write(at, setDown, nil); err != nil {
			return drop(err)
		}
	}
	if err := put(dir, files, p.Leave); err != nil {
		if back, e := readPlan(aside); e == nil {
			if old, e := load(aside, back.Files); e == nil {
				put(dir, old, nil)
			}
		}
		return drop(err)
	}
	return true, os.RemoveAll(at)
}

func stageInto(at string, made time.Time, files map[string][]byte, leave []string) error {
	if err := os.RemoveAll(at); err != nil {
		return err
	}
	p := plan{Made: made, Files: []string{}, Leave: leave}
	for name, b := range files {
		if err := write(filepath.Join(at, "files"), name, b); err != nil {
			return err
		}
		p.Files = append(p.Files, name)
	}
	said, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return write(at, planned, said)
}

// Undo says when the last restore happened, if it can still be taken back.
func Undo(dir string) (time.Time, bool) {
	p, err := readPlan(filepath.Join(dir, before))
	return p.Made, err == nil
}

// StageUndo makes what was there before the last restore ready to go back at the next start.
func StageUndo(dir string) error {
	at := filepath.Join(dir, before)
	p, err := readPlan(at)
	if err != nil {
		return errors.New("There is no restore to take back")
	}
	files, err := load(at, p.Files)
	if err != nil {
		return fmt.Errorf("What was there before can't be read: %w", err)
	}
	return stage(dir, p.Made, files, nil)
}

// Forget removes what a restore set aside or has waiting, so that something the person cleared is not still there.
func Forget(dir string) error {
	return errors.Join(os.RemoveAll(filepath.Join(dir, before)), os.RemoveAll(filepath.Join(dir, pending)))
}
