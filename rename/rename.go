// Package rename gives many files their new names at once. All names are looked at before any file is touched.
package rename

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Good refuses a name Windows does not allow, or one that points outside the folder.
func Good(n string) bool {
	return n != "" && len(n) < 255 && !strings.ContainsAny(n, `\/:*?"<>|`) && strings.Trim(n, ". ") != "" && !strings.HasSuffix(n, " ") && !strings.HasSuffix(n, ".")
}

// Check says why the files in dir can't be named so, or nil. No new name may belong to anything that is there, so nothing
// is ever written over, and two files can't swap names in one go.
func Check(dir string, names, tos []string) error {
	if len(names) == 0 || len(names) != len(tos) {
		return errors.New("Every file needs a new name")
	}
	var taken []string
	for i, to := range tos {
		if !Good(names[i]) || !Good(to) {
			return errors.New("Windows does not allow that name: " + to)
		}
		low := strings.ToLower(to)
		if slices.Contains(taken, low) {
			return errors.New("Two files would be named " + to)
		}
		taken = append(taken, low)
		if strings.EqualFold(to, names[i]) {
			continue
		}
		if _, err := os.Lstat(filepath.Join(dir, to)); err == nil {
			return errors.New("Something here is already named " + to)
		}
	}
	return nil
}

// Do renames one after the other and stops at the first that fails.
func Do(dir string, names, tos []string) error {
	for i, n := range names {
		if n == tos[i] {
			continue
		}
		if os.Rename(filepath.Join(dir, n), filepath.Join(dir, tos[i])) != nil {
			return errors.New(n + " could not be renamed. It may be open in a program")
		}
	}
	return nil
}

// Done says if the file now lies under its new name: the old one is gone, or differs only in capitals.
func Done(from, to string) bool {
	l, err := os.ReadDir(filepath.Dir(to))
	if err != nil {
		return false
	}
	has := func(n string) bool { return slices.ContainsFunc(l, func(e os.DirEntry) bool { return e.Name() == n }) }
	return has(filepath.Base(to)) && !has(filepath.Base(from))
}
