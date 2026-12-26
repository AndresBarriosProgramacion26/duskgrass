package threat

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
)

/* Decoys: hidden files that nobody has a reason to touch. A program that rewrites, renames or removes everything in a
   folder touches them too, which is what ransomware does. */

// Decoy is one, and what was in it.
type Decoy struct {
	Path string `json:"path"`
	Sum  string `json:"sum"`
}

// names sort to the start and the end of a folder, so that one of them is met early whichever way it is gone through.
var names = []string{"!accounts old.xlsx", "~passport scan copy.docx"}

func sum(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

// Plant writes decoys into each folder that exists. A file already there is never written over. hide may be nil.
func Plant(dirs []string, hide func(string)) (l []Decoy, err error) {
	for _, d := range dirs {
		if i, e := os.Stat(d); e != nil || !i.IsDir() {
			continue
		}
		for _, n := range names {
			p := filepath.Join(d, n)
			b := make([]byte, 4<<10)
			rand.Read(b)
			copy(b, "PK\x03\x04") // what such a file starts with
			f, e := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
			if e != nil {
				continue
			}
			_, e = f.Write(b)
			if f.Close(); e != nil {
				os.Remove(p)
				continue
			}
			if hide != nil {
				hide(p)
			}
			l = append(l, Decoy{p, sum(b)})
		}
	}
	if len(l) == 0 {
		return nil, errors.New("No folder could take a decoy")
	}
	return l, nil
}

// Changed gives the decoys that are gone or are not what was written. One that can't be read right now is left out, as
// another program may only be holding it.
func Changed(l []Decoy) (out []string) {
	for _, d := range l {
		b, err := os.ReadFile(d.Path)
		switch {
		case errors.Is(err, os.ErrNotExist):
			if _, e := os.Stat(filepath.Dir(d.Path)); e == nil { // a whole folder or drive that is away says nothing
				out = append(out, d.Path)
			}
		case err == nil && sum(b) != d.Sum:
			out = append(out, d.Path)
		}
	}
	return out
}

// Remove takes away the decoys that are still as written. What was changed stays, to be looked at.
func Remove(l []Decoy) {
	for _, d := range l {
		if b, err := os.ReadFile(d.Path); err == nil && sum(b) == d.Sum {
			os.Remove(d.Path)
		}
	}
}
