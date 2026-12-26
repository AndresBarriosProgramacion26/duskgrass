package hosting

/* A copy of a service's backups on this PC, so that they outlive the server. The backups are a restic repository, whose
   files never change once written and are named for the SHA-256 of what is in them. So a copy only ever fetches what is
   new, and can tell by itself whether a file arrived whole. */

import (
	"archive/tar"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// storeName is every file a copy is made of: the repository, its key and the first sign-in password.
var storeName = regexp.MustCompile(`^(key|password|repo/config|repo/(keys|snapshots|index)/[0-9a-f]{64}|repo/data/[0-9a-f]{2}/[0-9a-f]{64})$`)

const storeList = `[ -f "$D/backups/repo/config" ] || { say none; exit 0; }
[ -f "$D/password" ] && cp "$D/password" "$D/backups/password"
cd "$D/backups" || exit 0
find repo key password -type f -exec wc -c {} + 2>/dev/null | while read -r n f; do say file "$n" "$f"; done
say config "$(sha256sum repo/config | cut -d' ' -f1)"
for b in $(sort -r list 2>/dev/null); do say backup "$ID" "$b"; done
say stored
`

const take = `cd "$D/backups" || exit 1
printf '%s\n' "$BACKUP" | tar -cf - -T -
`

// putBack takes in what GiveCommand unpacked: the backups, their key and the first password. Nothing is overwritten.
const putBack = `[ -f "$D/incoming/repo/config" ] && [ -s "$D/incoming/key" ] || { say nobackup; exit 0; }
[ -e "$D/backups/repo/config" ] && { say hasbackups; exit 0; }
who
"$E" image inspect "$RESTIC" >/dev/null 2>&1 || "$E" pull "$RESTIC" >/dev/null 2>&1 || { say nodownload; exit 0; }
mkdir -p "$D/backups" "$D/data" "$D/files" "$D/cache"
mv "$D/incoming/repo" "$D/incoming/key" "$D/backups/" || { say nopack; exit 0; }
[ -e "$D/incoming/password" ] && [ ! -e "$D/password" ] && mv "$D/incoming/password" "$D/password"
rm -rf "$D/incoming"
own
if [ "$U" = 1000:1000 ] && [ "$(id -u)" = 0 ]; then chown -R 1000:1000 "$D/backups"; fi
index && [ -s "$D/backups/list" ] || { say badpack; exit 0; }
say putback
`

// Store is what the server has of one service's backups.
type Store struct {
	Files  map[string]int64 // name to size
	Config string           // the SHA-256 of repo/config, which says which repository it is
	Newest string           // the newest backup in it
}

// ReadStore takes the answer to StoreScript apart. An empty store has no files.
func ReadStore(out string) (s Store, err error) {
	s.Files = map[string]int64{}
	whole := false
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || f[0] != "host" {
			continue
		}
		switch f[1] {
		case "none", "stored":
			whole = true
		case "busy":
			return s, errors.New("Something else is being done with it on the server")
		case "noengine":
			return s, errEngine
		case "noaccess":
			return s, errAccess
		case "file":
			n, e := strconv.ParseInt(at(f, 2), 10, 64)
			if e == nil && storeName.MatchString(at(f, 3)) {
				s.Files[f[3]] = n
			}
		case "config":
			s.Config = at(f, 2)
		case "backup":
			if b := at(f, 3); BackupName(b) && b > s.Newest {
				s.Newest = b
			}
		}
	}
	if !whole {
		return s, errOdd
	}
	return s, nil
}

// GiveCommand is what the server runs to take a copy back, as a tar on its input. It refuses where backups already are.
func GiveCommand(id string) (string, error) {
	if _, ok := Find(id); !ok {
		return "", errNot
	}
	return `sh -c 'umask 077; d="$HOME/duskgrass-services/` + id + `"; [ -e "$d/backups/repo/config" ] && exit 3; rm -rf "$d/incoming"; mkdir -p "$d/incoming" && tar -C "$d/incoming" -xf -'`, nil
}

// Missing are the files the copy in dir does not have yet, and how much they are.
func (s Store) Missing(dir string) (names []string, size int64) {
	for n, z := range s.Files {
		i, err := os.Stat(filepath.Join(dir, filepath.FromSlash(n)))
		if err != nil || i.Size() != z || n == "key" || n == "password" {
			names, size = append(names, n), size+z
		}
	}
	slices.Sort(names)
	return names, size
}

// Begin keeps an earlier copy aside when the server now has another repository, so that a server set up anew, or
// wiped, never takes the old copy's place.
func (s Store) Begin(dir string, now time.Time) error {
	b, err := os.ReadFile(filepath.Join(dir, "repo", "config"))
	if errors.Is(err, fs.ErrNotExist) || err == nil && s.sameConfig(b) {
		return nil
	}
	if err != nil {
		return err
	}
	return os.Rename(dir, dir+"-earlier-"+now.Format("20060102-150405"))
}

func (s Store) sameConfig(b []byte) bool {
	h := sha256.Sum256(b)
	return s.Config == "" || hex.EncodeToString(h[:]) == s.Config
}

// named says whether a file's content is what its name says. The config and the two secrets are not named that way.
func named(name string, sum []byte) bool {
	b := path.Base(name)
	return len(b) != 64 || hex.EncodeToString(sum) == b
}

// Unpack writes a tar of asked-for files into dir, each only once it is whole and is what its name says.
func (s Store) Unpack(dir string, r io.Reader, asked []string, progress func(int64)) error {
	left := map[string]bool{}
	for _, n := range asked {
		left[n] = true
	}
	var done int64
	for t := tar.NewReader(r); ; {
		h, err := t.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return errors.New("The copy was cut off")
		}
		if !left[h.Name] || h.Typeflag != tar.TypeReg || h.Size != s.Files[h.Name] {
			return errOdd
		}
		to := filepath.Join(dir, filepath.FromSlash(h.Name))
		if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
			return err
		}
		f, err := os.OpenFile(to+".part", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
		if err != nil {
			return err
		}
		sum := sha256.New()
		_, err = io.Copy(io.MultiWriter(f, sum), t)
		if e := f.Sync(); err == nil {
			err = e
		}
		if e := f.Close(); err == nil {
			err = e
		}
		if err != nil || !named(h.Name, sum.Sum(nil)) {
			os.Remove(to + ".part")
			return errors.New("A file arrived damaged")
		}
		if err := os.Rename(to+".part", to); err != nil {
			return err
		}
		delete(left, h.Name)
		done += h.Size
		if progress != nil {
			progress(done)
		}
	}
	if len(left) > 0 {
		return errors.New("The copy was cut off")
	}
	return nil
}

// Settle is called once everything is there: it takes away what the server no longer keeps, and notes how new the copy
// is. An empty answer from the server takes nothing away.
func (s Store) Settle(dir string) error {
	if s.Newest == "" || len(s.Files) == 0 {
		return nil
	}
	if n, _ := s.Missing(dir); slices.ContainsFunc(n, func(n string) bool { return n != "key" && n != "password" }) {
		return errors.New("The copy is not complete")
	}
	err := filepath.WalkDir(filepath.Join(dir, "repo"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		n, _ := filepath.Rel(dir, p)
		if _, ok := s.Files[filepath.ToSlash(n)]; !ok {
			return os.Remove(p)
		}
		return nil
	})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "newest"), []byte(s.Newest), 0o600)
}

// Verify reads the whole copy again. A file that is no longer what its name says is taken away, so that the next copy
// fetches it again, and the copy stops counting until then.
func Verify(dir string) (bad int, err error) {
	err = filepath.WalkDir(filepath.Join(dir, "repo"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		sum := sha256.New()
		_, err = io.Copy(sum, f)
		f.Close()
		if err != nil || named(filepath.ToSlash(p), sum.Sum(nil)) {
			return err
		}
		bad++
		os.Remove(filepath.Join(dir, "newest"))
		return os.Remove(p)
	})
	return bad, err
}

// Copied is the newest backup in the complete copy in dir, or nothing.
func Copied(dir string) string {
	b, _ := os.ReadFile(filepath.Join(dir, "newest"))
	if n := string(b); BackupName(n) {
		return n
	}
	return ""
}

// Made is when a backup was made.
func Made(name string) (time.Time, bool) {
	if len(name) < 15 {
		return time.Time{}, false
	}
	t, err := time.Parse("20060102-150405", name[:15])
	return t, err == nil
}

// Pack writes the copy in dir as a tar, to be given back to a server.
func Pack(dir string, w io.Writer) error {
	if Copied(dir) == "" {
		return errors.New("There is no complete copy on this PC")
	}
	t := tar.NewWriter(w)
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		n, _ := filepath.Rel(dir, p)
		if n = filepath.ToSlash(n); !storeName.MatchString(n) {
			return nil
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		i, err := f.Stat()
		if err != nil {
			return err
		}
		if err := t.WriteHeader(&tar.Header{Name: n, Mode: 0o600, Size: i.Size(), Typeflag: tar.TypeReg}); err != nil {
			return err
		}
		_, err = io.Copy(t, f)
		return err
	})
	if err != nil {
		return err
	}
	return t.Close()
}
