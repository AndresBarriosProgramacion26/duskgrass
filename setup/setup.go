// Package setup puts Duskgrass's program where it stays, and takes away exactly what it put there. It knows nothing about
// Windows; the registry and the Start menu are the program's part.
package setup

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const Name = "Duskgrass.exe"

// Programs that Duskgrass makes of itself beside the one in use.
var copies = []string{Name, "Duskgrass-good.exe", "Duskgrass-guard.exe", "Duskgrass-good.exe.guards"}

// Put copies the program at from into dir and says where it now is. The one that was there is first kept as the good copy,
// unless there is one already, so that an update which fails to start has somewhere to go back to.
func Put(from, dir string) (string, error) {
	to := filepath.Join(dir, Name)
	if same(from, to) {
		return to, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	good := filepath.Join(dir, copies[1])
	if _, err := os.Stat(good); errors.Is(err, os.ErrNotExist) {
		if _, err := os.Stat(to); err == nil {
			if err := replace(to, good); err != nil {
				return "", err
			}
		}
	}
	return to, replace(from, to)
}

// Own lists what Duskgrass made in dir, apart from its data folder. Anything else there belongs to someone else.
func Own(dir string) (files []string) {
	for _, n := range copies {
		for _, p := range []string{n, n + ".new"} {
			if _, err := os.Stat(filepath.Join(dir, p)); err == nil {
				files = append(files, filepath.Join(dir, p))
			}
		}
	}
	return
}

// Download says whether exe is a release download, which offers to install when it is opened with nothing else said. A
// browser may have added a number to the name.
func Download(exe string) bool {
	n := strings.ToLower(filepath.Base(exe))
	return strings.HasPrefix(n, "duskgrass-setup") && strings.HasSuffix(n, ".exe")
}

// Installed says whether exe is one of the programs in dir.
func Installed(exe, dir string) bool {
	if !strings.EqualFold(filepath.Clean(filepath.Dir(exe)), filepath.Clean(dir)) {
		return false
	}
	for _, n := range copies {
		if strings.EqualFold(filepath.Base(exe), n) {
			return true
		}
	}
	return false
}

func same(a, b string) bool {
	x, err := os.Stat(a)
	if err != nil {
		return false
	}
	y, err := os.Stat(b)
	return err == nil && os.SameFile(x, y)
}

// replace writes beside to and moves over it, so that a copy cut off leaves the old file as it was.
func replace(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to+".new", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o700)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err == nil {
		err = out.Sync()
	}
	if c := out.Close(); err == nil {
		err = c
	}
	if err != nil {
		os.Remove(to + ".new")
		return err
	}
	return os.Rename(to+".new", to)
}
