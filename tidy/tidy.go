// Package tidy changes one page of the knowledge base on the server that keeps it. The copy on this PC is for reading,
// so a change is made there, in its git folder, where it can be taken back. It does one of two things and nothing else.
package tidy

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

const (
	Checked = "checked" // the person says the page is right
	Retire  = "retire"  // the page moves out of the way; nothing is deleted
)

var (
	page = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}/[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)
	repo = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}(/[A-Za-z0-9][A-Za-z0-9_-]{0,63}){0,5}$`)
	day  = regexp.MustCompile(`^\d{4}-\d\d-\d\d$`)
)

// Script is what the server's shell runs. Nothing goes into it that has not passed one of the patterns above.
// seen is the page as the person read it: when the server has another one, nothing is changed.
func Script(what, dir, id string, seen []byte, today string) (string, error) {
	if !repo.MatchString(dir) || !page.MatchString(id) || strings.Contains(id, "..") || !day.MatchString(today) || what != Checked && what != Retire {
		return "", errors.New("That page can't be changed from here")
	}
	sum := sha256.Sum256(seen)
	s := fmt.Sprintf(`set -eu
say() { echo "tidy $1"; exit 0; }
cd "$HOME/%s" 2>/dev/null || say norepo
git rev-parse --is-inside-work-tree >/dev/null 2>&1 || say norepo
f='%s.md'
[ -f "$f" ] && [ ! -L "$f" ] || say gone
[ "$(sha256sum < "$f" | cut -d' ' -f1)" = '%x' ] || say changed
t=$(mktemp)
trap 'rm -f "$t"' EXIT
`, dir, id, sum)
	if what == Checked {
		return s + fmt.Sprintf(`[ "$(head -n 1 "$f" | tr -d '\r')" = '---' ] || say nohead
awk -v d='%s' '
function line(k, v) { if (!(k in done)) { print k ": " v; done[k] = 1 } }
NR == 1 { print; head = 1; next }
head && /^---/ { line("status", "verified"); line("as_of", d); line("updated", d); head = 0; print; next }
head && /^status:/ { line("status", "verified"); next }
head && /^as_of:/ { line("as_of", d); next }
head && /^updated:/ { line("updated", d); next }
{ print }
' "$f" > "$t"
cat "$t" > "$f"
say done
`, today), nil
	}
	name := id[strings.Index(id, "/")+1:]
	return s + fmt.Sprintf(`to='imported/retired/%s.md'
[ ! -e "$to" ] || say taken
mkdir -p imported/retired
awk -v note='> Retired %s by the owner from Duskgrass. It was %s.md.' '
NR == 1 && /^---/ { print; head = 1; next }
NR == 1 { print note; print ""; print; next }
head && /^---/ { print; print ""; print note; head = 0; next }
{ print }
' "$f" > "$t"
cat "$t" > "$f"
git mv -- "$f" "$to" 2>/dev/null || mv -- "$f" "$to"
say done
`, name, today, id), nil
}

// Read takes the server's answer: nil when the page was changed, else why nothing was.
func Read(out string) error {
	for _, l := range strings.Split(out, "\n") {
		switch strings.TrimSpace(l) {
		case "tidy done":
			return nil
		case "tidy norepo":
			return errors.New("The notes are not where server.json says. Nothing was changed")
		case "tidy gone":
			return errors.New("That page is not on the server any more. Nothing was changed")
		case "tidy changed":
			return errors.New("The page changed on the server since this copy. Look again in a few minutes. Nothing was changed")
		case "tidy nohead":
			return errors.New("That page has no heading block to mark. Nothing was changed")
		case "tidy taken":
			return errors.New("A retired page of that name is there already. Nothing was changed")
		}
	}
	return errors.New("The server did not say whether it was done. Open the page again in a few minutes")
}
