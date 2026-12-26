// Package hearkit carries the speech engine inside Duskgrass.exe, so that dictation works wherever the program was put:
// installed, updated or only copied. The files are built by hear/build.sh; the speech model is not among them and is
// downloaded only after a yes.
package hearkit

import (
	"bytes"
	"compress/gzip"
	"embed"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

//go:embed files
var files embed.FS

// Engine is the program among the files.
const Engine = "Duskgrass-hear.exe"

// Has says whether this build carries the engine.
func Has() bool { return has(files) }

func has(f fs.FS) bool { _, err := fs.Stat(f, "files/"+Engine+".gz"); return err == nil }

// Unpack puts the engine's files in dir. A file that is already there is read and compared, so that one from an older
// version, a half-written one or a changed one is replaced before anything runs it.
func Unpack(dir string) error { return unpack(files, dir) }

func unpack(f fs.FS, dir string) error {
	all, err := fs.ReadDir(f, "files")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	for _, e := range all {
		name, packed := strings.CutSuffix(e.Name(), ".gz")
		if !packed {
			continue
		}
		b, err := fs.ReadFile(f, path.Join("files", e.Name()))
		if err != nil {
			return err
		}
		z, err := gzip.NewReader(bytes.NewReader(b))
		if err != nil {
			return err
		}
		want, err := io.ReadAll(z)
		if err != nil {
			return err
		}
		to := filepath.Join(dir, name)
		if have, err := os.ReadFile(to); err == nil && bytes.Equal(have, want) {
			continue
		}
		if err := os.WriteFile(to+".new", want, 0o700); err != nil {
			return err
		}
		if err := os.Rename(to+".new", to); err != nil {
			return err
		}
	}
	return nil
}
