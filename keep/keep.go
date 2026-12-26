// Package keep holds a small copy of a program's settings from before an update, so that going back brings them too.
// Only the newest copy for each program stays, caches are left out, and the oldest copies go first when room runs short.
package keep

import (
	"archive/zip"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	Each = 200 << 20 // the most one program's settings may be, before packing
	All  = 1 << 30   // the most all copies take
)

var ErrLarge = errors.New("Its settings are too large to keep a copy of")

// Find looks for the folders that are plainly this program's: named as it is, directly or under its maker's name.
func Find(roots []string, name, maker string) (found []string) {
	name, maker = strings.TrimSpace(name), strings.TrimSpace(maker)
	for _, root := range roots {
		for _, p := range [][]string{{name}, {maker, name}} {
			if root == "" || slices.ContainsFunc(p, func(s string) bool { return s == "" || s == "." || s == ".." || strings.ContainsAny(s, `/\:`) }) {
				continue
			}
			dir := filepath.Join(append([]string{root}, p...)...)
			if i, err := os.Lstat(dir); err == nil && i.IsDir() && !slices.Contains(found, dir) {
				found = append(found, dir)
			}
		}
	}
	return found
}

var caches = []string{"cache", "caches", "code cache", "gpucache", "shadercache", "cachestorage", "crashpad", "crashes", "logs", "temp", "tmp"}

func walk(dir string, f func(path string, i fs.FileInfo) error) error {
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && path != dir && slices.Contains(caches, strings.ToLower(d.Name())):
			return filepath.SkipDir
		case !d.Type().IsRegular(): // links are not followed
			return nil
		}
		i, err := d.Info()
		if err != nil {
			return err
		}
		return f(path, i)
	})
}

// Fits says whether the folders are small enough to keep, and can be read through.
func Fits(folders []string) error {
	var total int64
	for _, dir := range folders {
		if err := walk(dir, func(_ string, i fs.FileInfo) error {
			if total += i.Size(); total > Each {
				return ErrLarge
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

// Save packs the folders into one file in store. The folder's number is the first part of each name in it, and the file
// is named by its sum, so the same settings are never kept twice. A file that can't be read, as when the program holds
// it open, fails the whole copy: half a copy is worse than none.
func Save(store string, folders []string) (path string, size int64, sum string, err error) {
	if err := Fits(folders); err != nil {
		return "", 0, "", err
	}
	if err := os.MkdirAll(store, 0o700); err != nil {
		return "", 0, "", err
	}
	f, err := os.CreateTemp(store, "*.new")
	if err != nil {
		return "", 0, "", err
	}
	defer os.Remove(f.Name()) // it has its own name by then, when all went well
	defer f.Close()
	h := sha256.New()
	z := zip.NewWriter(io.MultiWriter(f, h))
	for n, dir := range folders {
		if err == nil {
			err = walk(dir, func(path string, _ fs.FileInfo) error {
				rel, err := filepath.Rel(dir, path)
				if err != nil {
					return err
				}
				w, err := z.Create(strconv.Itoa(n) + "/" + filepath.ToSlash(rel))
				if err != nil {
					return err
				}
				r, err := os.Open(path)
				if err != nil {
					return err
				}
				defer r.Close()
				_, err = io.Copy(w, r)
				return err
			})
		}
	}
	if err = cmp.Or(err, z.Close()); err != nil {
		return "", 0, "", err
	}
	info, err := f.Stat()
	if err := cmp.Or(err, f.Close()); err != nil {
		return "", 0, "", err
	}
	sum = hex.EncodeToString(h.Sum(nil))
	path = filepath.Join(store, sum+".zip")
	if err := os.Rename(f.Name(), path); err != nil {
		return "", 0, "", err
	}
	return path, info.Size(), sum, nil
}

// Restore puts the files back over what is there. Each folder is first set aside beside itself, and comes back if this
// fails; what it holds that the copy does not, such as caches, stays in the one set aside.
func Restore(from string, folders []string) (err error) {
	z, err := zip.OpenReader(from)
	if err != nil {
		return err
	}
	defer z.Close()
	aside := []string{}
	defer func() {
		if err != nil {
			for _, dir := range aside {
				os.RemoveAll(dir)
				os.Rename(dir+".before-going-back", dir)
			}
		}
	}()
	for _, dir := range folders {
		os.RemoveAll(dir + ".before-going-back")
		if err := os.Rename(dir, dir+".before-going-back"); err == nil {
			aside = append(aside, dir)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	for _, e := range z.File {
		n, rel, _ := strings.Cut(e.Name, "/")
		i, nerr := strconv.Atoi(n)
		if nerr != nil || i < 0 || i >= len(folders) || !filepath.IsLocal(filepath.FromSlash(rel)) {
			return errors.New("The kept copy is damaged")
		}
		path := filepath.Join(folders[i], filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		r, err := e.Open()
		if err != nil {
			return err
		}
		w, err := os.Create(path)
		if err != nil {
			r.Close()
			return err
		}
		_, err = io.Copy(w, io.LimitReader(r, Each))
		r.Close()
		if err = cmp.Or(err, w.Close()); err != nil {
			return err
		}
	}
	return nil
}

// Prune drops the oldest copies in dir until they take no more than most.
func Prune(dir string, most int64) {
	entries, _ := os.ReadDir(dir)
	var l []fs.FileInfo
	var total int64
	for _, e := range entries {
		if i, err := e.Info(); err == nil && !e.IsDir() && strings.HasSuffix(e.Name(), ".zip") {
			l, total = append(l, i), total+i.Size()
		}
	}
	slices.SortFunc(l, func(a, b fs.FileInfo) int { return a.ModTime().Compare(b.ModTime()) })
	for _, i := range l {
		if total <= most {
			return
		}
		if os.Remove(filepath.Join(dir, i.Name())) == nil {
			total -= i.Size()
		}
	}
}
