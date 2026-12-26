// Package skill reads Agent Skills (agentskills.io): a folder with a SKILL.md that tells an AI how to do one kind of work.
// Many tools already write and share them, for every field, so Duskgrass takes them as they are.
//
// A skill is only ever read. Nothing in its folder is run, and what it says shapes an answer in words, nothing else.
// Which ones the person added is kept by package addon, with every other add-on.
package skill

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"field/yes"

	"go.yaml.in/yaml/v3"
)

const (
	mostFound = 200
	mostFiles = 200
	mostBytes = 5 << 20
	mostMain  = 64 << 10 // SKILL.md
	// MostText is how many bytes of one file an AI is given.
	MostText = 24000
)

// File is the one file every skill has.
const File = "SKILL.md"

// Skill is one skill's folder as it is now.
type Skill struct {
	Name    string // lower case, digits and hyphens
	About   string // what it is for, on one line
	License string
	Dir     string
	Files   []string // every file in it, with / between folders
	Runs    bool     // it carries programs or scripts, which Duskgrass never runs
	Hash    string   // of every file's name and contents
	body    string
}

var (
	nameRe  = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	runExts = []string{".py", ".js", ".mjs", ".cjs", ".ts", ".sh", ".ps1", ".psm1", ".bat", ".cmd", ".exe", ".dll", ".msi", ".vbs", ".rb", ".pl", ".jar", ".com", ".scr"}

	errNot = errors.New("It is not a skill: SKILL.md must start with a name and a description")
)

// Read reads the skill in dir.
func Read(dir string) (s Skill, err error) {
	s.Dir = dir
	h := sha256.New()
	total := int64(0)
	var main []byte
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return errors.New("One of its files can't be read")
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() { // a link could point anywhere, and change without the folder changing
			return errors.New("It holds a link to somewhere else, so it can't be taken in")
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if len(s.Files) >= mostFiles {
			return errors.New("It has too many files")
		}
		f, err := os.Open(p)
		if err != nil {
			return errors.New("One of its files can't be read")
		}
		defer f.Close()
		b, err := io.ReadAll(io.LimitReader(f, mostBytes-total+1))
		if err != nil {
			return errors.New("One of its files can't be read")
		}
		if total += int64(len(b)); total > mostBytes {
			return errors.New("It is too large")
		}
		fmt.Fprintf(h, "%q %d\n", rel, len(b))
		h.Write(b)
		s.Files = append(s.Files, rel)
		s.Runs = s.Runs || slices.Contains(runExts, strings.ToLower(path.Ext(rel)))
		if rel == File {
			main = b
		}
		return nil
	})
	if err != nil {
		return Skill{}, err
	}
	if main == nil || len(main) > mostMain || !utf8.Valid(main) {
		return Skill{}, errNot
	}
	main = bytes.ReplaceAll(bytes.TrimPrefix(main, []byte("\ufeff")), []byte("\r\n"), []byte("\n"))
	rest, ok := bytes.CutPrefix(main, []byte("---\n"))
	if !ok {
		return Skill{}, errNot
	}
	front, body, ok := bytes.Cut(rest, []byte("\n---"))
	if !ok {
		return Skill{}, errNot
	}
	var head struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
		License     string `yaml:"license"`
	}
	if yaml.Unmarshal(front, &head) != nil {
		return Skill{}, errNot
	}
	s.Name, s.About, s.License = head.Name, yes.Clean(head.Description), yes.Clean(head.License)
	if len(s.Name) > 64 || !nameRe.MatchString(s.Name) || s.About == "" || len([]rune(s.About)) > 1024 {
		return Skill{}, errNot
	}
	s.body = strings.TrimSpace(string(body))
	s.Hash = hex.EncodeToString(h.Sum(nil))
	return s, nil
}

// Text is what an AI is given of it: the instructions, or else one of the other files in its folder.
func (s Skill) Text(file string) (string, error) {
	t := s.body
	if file != "" && file != File {
		if !slices.Contains(s.Files, file) { // only a file that was part of what was added
			return "", errors.New("The skill has no file of that name")
		}
		f, err := os.Open(filepath.Join(s.Dir, filepath.FromSlash(file)))
		if err != nil {
			return "", errors.New("That file can't be read")
		}
		defer f.Close()
		b, err := io.ReadAll(io.LimitReader(f, MostText+utf8.UTFMax))
		if err != nil || bytes.IndexByte(b, 0) >= 0 {
			return "", errors.New("That file is not text")
		}
		t = string(b)
	}
	if len(t) > MostText {
		t = strings.ToValidUTF8(t[:MostText], "") + "\n[Cut here: the rest is too long]"
	}
	if !utf8.ValidString(t) {
		return "", errors.New("That file is not text")
	}
	return t, nil
}

// Find reads the skills under each root, one folder down or two (some tools group theirs). The first of a name counts.
func Find(roots ...string) (l []Skill) {
	seen := map[string]bool{}
	var look func(dir string, deeper bool)
	look = func(dir string, deeper bool) {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if len(l) >= mostFound {
				return
			}
			if !e.IsDir() {
				continue
			}
			sub := filepath.Join(dir, e.Name())
			if _, err := os.Lstat(filepath.Join(sub, File)); err != nil {
				if deeper {
					look(sub, false)
				}
				continue
			}
			if s, err := Read(sub); err == nil && !seen[s.Name] {
				seen[s.Name] = true
				l = append(l, s)
			}
		}
	}
	for _, r := range roots {
		look(r, true)
	}
	slices.SortFunc(l, func(a, b Skill) int { return cmp.Compare(a.Name, b.Name) })
	return l
}

// ID is the name it is kept under among the add-ons (package addon), which has less room than a skill's name.
func ID(name string) string {
	if id := "skill-" + name; len(id) <= 34 {
		return id
	}
	h := sha256.Sum256([]byte(name))
	return "skill-" + name[:19] + "-" + hex.EncodeToString(h[:4])
}
