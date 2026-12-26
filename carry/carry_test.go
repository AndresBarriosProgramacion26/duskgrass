package carry

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"filippo.io/age"
)

func init() { workFactor = 10 }

const pass = "correct horse battery"

func fill(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, s := range files {
		if err := write(dir, name, []byte(s)); err != nil {
			t.Fatal(err)
		}
	}
}

func all(t *testing.T, dir string) map[string]string {
	t.Helper()
	m := map[string]string{}
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			if d != nil && (d.Name() == before || d.Name() == pending) {
				return fs.SkipDir
			}
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		rel, _ := filepath.Rel(dir, p)
		m[filepath.ToSlash(rel)] = string(b)
		return nil
	})
	return m
}

var remembered = map[string]string{
	"settings.json": `{"bar":true}`, "learned.json": `{"words":{"a":"b"}}`, "log.jsonl": "one\ntwo\n",
	"signature.png": "\x89PNG\r\n\x00\x01\x02", "me/flow.json": `{"reminders":[1]}`, "me/areas.json": `{}`,
	"me/parts/model.json": `{}`, "claude/j1/job.json": `{"id":"j1"}`, "claude/j1/work/made/report é.txt": "done",
}
var ofThisPC = map[string]string{"me/claude.json": `{"program":"C:\\claude.exe"}`, "me/server.json": `{"host":"me@box"}`}
var left = map[string]string{
	"lighter.json": "off", "plug.json": "key", "browser/Default/Cookies": "secret", "webview/x": "cache",
	"models/picture/picture.gguf": "big", "me/flow-test.json": "test", "me/studyTest.json": "test",
	"claude/j1/home/auth.json": "token", "claude-box/a.txt": "x",
}

func full(t *testing.T) string {
	dir := t.TempDir()
	fill(t, dir, remembered)
	fill(t, dir, ofThisPC)
	fill(t, dir, left)
	return dir
}

func save(t *testing.T, dir, machine string) (string, Report) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "a"+End)
	r, err := Save(dir, file, pass, machine, time.Date(2026, 12, 24, 8, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	return file, r
}

func restore(t *testing.T, file, dir, machine string) {
	t.Helper()
	c, err := Open(file, pass)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Stage(dir, machine); err != nil {
		t.Fatal(err)
	}
	if did, err := Apply(dir); !did || err != nil {
		t.Fatal(did, err)
	}
}

func joined(m ...map[string]string) map[string]string {
	all := map[string]string{}
	for _, x := range m {
		maps.Copy(all, x)
	}
	return all
}

func TestMovesToAnotherPC(t *testing.T) {
	file, r := save(t, full(t), "old")
	if r.Files != len(remembered)+len(ofThisPC) || len(r.Left) != 0 {
		t.Fatal(r)
	}
	to := t.TempDir()
	restore(t, file, to, "new")
	if got := all(t, to); !maps.Equal(got, remembered) {
		t.Fatal(got)
	}
}

func TestSamePCGetsAllBack(t *testing.T) {
	dir := full(t)
	file, _ := save(t, dir, "one")
	for name := range joined(remembered, ofThisPC) {
		os.Remove(filepath.Join(dir, filepath.FromSlash(name)))
	}
	restore(t, file, dir, "one")
	if got, want := all(t, dir), joined(remembered, ofThisPC, left); !maps.Equal(got, want) {
		t.Fatal(got)
	}
}

func TestRestoreReplacesAndUndoTakesItBack(t *testing.T) {
	file, _ := save(t, full(t), "old")
	dir := t.TempDir()
	now := map[string]string{"settings.json": "new", "year.json": "newer days", "me/server.json": "this one's", "lighter.json": "off now"}
	fill(t, dir, now)
	restore(t, file, dir, "new")
	if got, want := all(t, dir), joined(remembered, map[string]string{"me/server.json": "this one's", "lighter.json": "off now"}); !maps.Equal(got, want) {
		t.Fatal(got)
	}
	if _, ok := Undo(dir); !ok {
		t.Fatal("no way back")
	}
	if err := StageUndo(dir); err != nil {
		t.Fatal(err)
	}
	if did, err := Apply(dir); !did || err != nil {
		t.Fatal(did, err)
	}
	if got := all(t, dir); !maps.Equal(got, now) {
		t.Fatal(got)
	}
	if err := Forget(dir); err != nil {
		t.Fatal(err)
	}
	if _, ok := Undo(dir); ok {
		t.Fatal("still there after forgetting")
	}
}

// A start that is cut off after some files went in still ends with the copy, and still knows what was there before.
func TestCutOffHalfWay(t *testing.T) {
	file, _ := save(t, full(t), "old")
	dir := t.TempDir()
	fill(t, dir, map[string]string{"settings.json": "mine"})
	c, _ := Open(file, pass)
	c.Stage(dir, "new")
	fill(t, filepath.Join(dir, before), nil)
	if err := stageInto(filepath.Join(dir, before), time.Now(), map[string][]byte{"settings.json": []byte("mine")}, nil); err != nil {
		t.Fatal(err)
	}
	fill(t, dir, map[string]string{pending + "/" + setDown: "", "settings.json": remembered["settings.json"]})
	if did, err := Apply(dir); !did || err != nil {
		t.Fatal(did, err)
	}
	StageUndo(dir)
	Apply(dir)
	if got := all(t, dir); !maps.Equal(got, map[string]string{"settings.json": "mine"}) {
		t.Fatal(got)
	}
}

func TestAFailedRestoreChangesNothing(t *testing.T) {
	file, _ := save(t, full(t), "old")
	dir := t.TempDir()
	fill(t, dir, map[string]string{"settings.json": "mine", "year.json": "days"})
	os.MkdirAll(filepath.Join(dir, "signature.png", "in the way"), 0o700)
	c, _ := Open(file, pass)
	c.Stage(dir, "new")
	if did, err := Apply(dir); did || err == nil {
		t.Fatal("it should say it failed")
	}
	if got := all(t, dir); !maps.Equal(got, map[string]string{"settings.json": "mine", "year.json": "days"}) {
		t.Fatal(got)
	}
	if did, err := Apply(dir); did || err != nil {
		t.Fatal("tried again", did, err)
	}
}

func TestNothingReadableInTheCopy(t *testing.T) {
	file, _ := save(t, full(t), "old")
	b, _ := os.ReadFile(file)
	for _, s := range []string{"settings", "me@box", "report", "reminders", "PK\x03\x04"} {
		if strings.Contains(string(b), s) {
			t.Error("readable:", s)
		}
	}
	if _, err := Open(file, "wrong horse"); !errors.Is(err, ErrWrong) {
		t.Error(err)
	}
	for _, cut := range [][]byte{b[:len(b)/2], b[:len(b)-1], append(append([]byte{}, b[:len(b)-20]...), make([]byte, 20)...), []byte("hello")} {
		bad := filepath.Join(t.TempDir(), "bad")
		os.WriteFile(bad, cut, 0o600)
		if _, err := Open(bad, pass); !errors.Is(err, ErrBad) {
			t.Error("damaged copy:", err)
		}
	}
}

func TestSaveRefuses(t *testing.T) {
	dir := full(t)
	file, _ := save(t, dir, "one")
	old, _ := os.ReadFile(file)
	if _, err := Save(dir, file, pass, "one", time.Now()); err == nil {
		t.Error("wrote over a copy")
	}
	if now, _ := os.ReadFile(file); string(now) != string(old) {
		t.Error("the old copy changed")
	}
	other := filepath.Join(t.TempDir(), "b")
	if _, err := Save(dir, other, "short", "one", time.Now()); !errors.Is(err, ErrShort) {
		t.Error(err)
	}
	if _, err := Save(t.TempDir(), other, pass, "one", time.Now()); !errors.Is(err, ErrNone) {
		t.Error(err)
	}
}

// A copy someone else made can't put a file anywhere it does not belong.
func TestAMadeUpCopy(t *testing.T) {
	made := func(name string) error {
		file := filepath.Join(t.TempDir(), "evil")
		f, _ := os.Create(file)
		lock, _ := age.NewScryptRecipient(pass)
		lock.SetWorkFactor(10)
		enc, _ := age.Encrypt(f, lock)
		z := zip.NewWriter(enc)
		w, _ := z.Create(name)
		w.Write([]byte("x"))
		said, _ := json.Marshal(Info{Version: 1, Files: map[string]string{name: sum([]byte("x"))}})
		w, _ = z.Create(manifest)
		w.Write(said)
		z.Close()
		enc.Close()
		f.Close()
		_, err := Open(file, pass)
		return err
	}
	if err := made("settings.json"); err != nil {
		t.Fatal("a good one:", err)
	}
	for _, name := range []string{"../settings.json", "me/../../x.json", "/etc/x", `me\..\x.json`, "C:/x.json", "claude/a/work/../../../x",
		"claude/a/work/x.txt:stream", "claude/a/work/CON", "claude/a/work/x. ", "Duskgrass.exe", "plug.json", "lighter.json", "me/x.exe", "restore-pending/plan.json"} {
		if err := made(name); !errors.Is(err, ErrBad) {
			t.Error(name, err)
		}
	}
}

// Every file the program names in its data folder is either remembered or left out on purpose.
func TestEveryDataFileIsDecided(t *testing.T) {
	named := regexp.MustCompile(`^[a-z0-9/-]+(\.(json|jsonl|log|txt|png))?$`)
	decided := func(rel string) bool {
		if Class(rel) != Not {
			return true
		}
		if _, ok := passing[rel]; ok {
			return true
		}
		top, _, _ := strings.Cut(rel, "/")
		_, ok := passing[top+"/"]
		return ok || rel == "me" || rel == "claude" || rel == "x" || rel == before || rel == pending
	}
	for _, dir := range []string{"..", "../browse"} {
		files, _ := filepath.Glob(dir + "/*.go")
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			tree, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(tree, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				fn, ok := call.Fun.(*ast.Ident)
				if !ok || fn.Name != "data" || len(call.Args) != 1 {
					return true
				}
				// data("name") or data("name" + apart + ".json")
				parts := []string{}
				ast.Inspect(call.Args[0], func(n ast.Node) bool {
					if l, ok := n.(*ast.BasicLit); ok && l.Kind == token.STRING {
						s, _ := strconv.Unquote(l.Value)
						parts = append(parts, s)
					}
					return true
				})
				sep := ""
				if _, join := call.Args[0].(*ast.CallExpr); join {
					sep = "/"
				}
				if rel := strings.Join(parts, sep); named.MatchString(rel) && !decided(rel) {
					t.Errorf("%s writes data/%s: add it to memory or passing in carry.go", file, rel)
				}
				return true
			})
		}
	}
}

func TestTooLargeToTakeIsNotRemoved(t *testing.T) {
	dir := t.TempDir()
	big := strings.Repeat("x", mostFile+1)
	fill(t, dir, map[string]string{"settings.json": "s", "claude/j/work/big.bin": big})
	file, r := save(t, dir, "one")
	if len(r.Left) != 1 || r.Files != 1 {
		t.Fatal(r.Left, r.Files)
	}
	restore(t, file, dir, "one")
	if got := all(t, dir); got["claude/j/work/big.bin"] != big {
		t.Fatal("it was removed")
	}
}
