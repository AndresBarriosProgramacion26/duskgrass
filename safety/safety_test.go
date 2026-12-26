// Package safety holds no code of its own. Its test reads Duskgrass's source, which is mostly Windows only and so can't be
// run everywhere, and fails when a way to do something without asking is added that nobody has looked at.
//
// The rule it guards: Duskgrass asks before deleting, sending, buying, installing or changing security, and what files and
// web pages say is never taken as an order.
package safety

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"field/router"
)

// atOnce are the actions that the box, a step or an AI that plugged in may name and that run without a yes. None deletes,
// sends, buys, installs or changes security. Add one here only when that is true of it.
var atOnce = []string{
	"mode", "app", "game", "volume", "mute", "unmute", "screen", "files", "put-away", "remind", "session", "program-volume",
	"lock", "quiet", "awake", "layout", "layout-keep", "net-forget-lookups",
	"tune", "time-zone", // the mouse, keys, looks and clock, each with its way back; never who may listen or look
	"sharing", // opens the page to send and receive; nothing is looked for or sent
	// these run at once for the person, and ask when an AI from outside names them (outsideAsks)
	"make", "draw", "finished", "web", "mic", "bluetooth", "sleep", "close-program", "phone", "project-stop", "grab", "grab-words",
}

// outside must ask when an AI from outside names them.
var outside = []string{"make", "draw", "finished", "web", "mic", "bluetooth", "sleep", "close-program", "phone", "project-stop", "grab", "grab-words"}

// mustAsk delete, install, end or change what starts, so they ask whoever names them.
var mustAsk = []string{
	"download", "windows-update", "go-back", "note-checked", "note-retire", "bin-forget", "bin-empty", "end-program", "earlier-forget", "install", "update",
	"remove", "protect", "protect-back", "watch-pause", "watch-resume", "watch-decoys", "watch-decoys-off", "restart", "shut-down", "sign-out", "bluetooth-forget", "startup-off", "startup-on",
}

type found struct {
	words bool // an AI is told of it
	level string
}

func file(t *testing.T, name string) *ast.File {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), "../"+name, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// listed reads every action written as {id: "...", ...}.
func listed(t *testing.T) map[string]found {
	l := map[string]found{}
	for _, name := range sources(t) { // a part brings its actions in its own file
		ast.Inspect(file(t, name), func(n ast.Node) bool {
			c, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			var id string
			var a found
			for _, e := range c.Elts {
				kv, ok := e.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				key, _ := kv.Key.(*ast.Ident)
				if key == nil {
					continue
				}
				switch key.Name {
				case "id":
					if b, ok := kv.Value.(*ast.BasicLit); ok {
						id, _ = strconv.Unquote(b.Value)
					}
				case "words":
					a.words = true
				case "level":
					if i, ok := kv.Value.(*ast.Ident); ok {
						a.level = i.Name
					}
				}
			}
			if id != "" {
				l[id] = a
			}
			return true
		})
	}
	if len(l) < 30 {
		t.Fatalf("only %d actions were read, so this test no longer reads the list", len(l))
	}
	return l
}

// The rules of package router act on a request with no AI.
func TestCheapStepsNeverDoWhatAsks(t *testing.T) {
	all := listed(t)
	for id, a := range all {
		if router.Plain(id) && (a.level == "asks" || !slices.Contains(atOnce, id) || slices.Contains(outside, id)) {
			t.Errorf("a rule may %q, which was not looked at", id)
		}
	}
}

// sources are the program's own files, where actions and parts are written.
func sources(t *testing.T) (l []string) {
	t.Helper()
	all, err := filepath.Glob("../*.go")
	if err != nil || len(all) < 20 {
		t.Fatal("the source was not found")
	}
	for _, f := range all {
		if !strings.HasSuffix(f, "_test.go") {
			l = append(l, filepath.Base(f))
		}
	}
	return l
}

func TestOnlyWhatWasLookedAtRunsWithoutAYes(t *testing.T) {
	for id, a := range listed(t) {
		if a.words && a.level != "asks" && !slices.Contains(atOnce, id) {
			t.Errorf("%q can be named by an AI and runs without a yes. Make it level: asks, or add it to atOnce if it can't delete, send, buy, install or change security", id)
		}
	}
}

func TestWhatDeletesOrInstallsAsks(t *testing.T) {
	l := listed(t)
	for _, id := range mustAsk {
		if a, ok := l[id]; ok && a.level != "asks" {
			t.Errorf("%q does not ask", id)
		}
	}
	for _, id := range []string{"remove", "install", "bin-empty", "download"} {
		if _, ok := l[id]; !ok {
			t.Errorf("%q was not found, so this test may not be reading the list", id)
		}
	}
}

// keys gives the string keys of the map written in the declaration or function of that name.
func keys(t *testing.T, name, of string) (l []string) {
	for _, d := range file(t, name).Decls {
		var in ast.Node
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Name.Name == of {
				in = d
			}
		case *ast.GenDecl:
			for _, s := range d.Specs {
				if v, ok := s.(*ast.ValueSpec); ok && v.Names[0].Name == of {
					in = v
				}
			}
		}
		if in == nil {
			continue
		}
		ast.Inspect(in, func(n ast.Node) bool {
			if kv, ok := n.(*ast.KeyValueExpr); ok {
				if b, ok := kv.Key.(*ast.BasicLit); ok && b.Kind == token.STRING {
					s, _ := strconv.Unquote(b.Value)
					l = append(l, s)
				}
			}
			return true
		})
	}
	return l
}

func TestAnAIFromOutsideIsAskedFor(t *testing.T) {
	l := keys(t, "plugs.go", "outsideAsks")
	for _, id := range outside {
		if !slices.Contains(l, id) {
			t.Errorf("%q no longer asks when an AI from outside names it", id)
		}
	}
}

// calls gives the names of everything a function calls.
func calls(t *testing.T, name, fn string) (l []string, ok bool) {
	for _, d := range file(t, name).Decls {
		if f, is := d.(*ast.FuncDecl); is && f.Name.Name == fn {
			ok = true
			ast.Inspect(f, func(n ast.Node) bool {
				if c, is := n.(*ast.CallExpr); is {
					switch x := c.Fun.(type) {
					case *ast.Ident:
						l = append(l, x.Name)
					case *ast.SelectorExpr:
						l = append(l, x.Sel.Name)
					}
				}
				return true
			})
		}
	}
	return l, ok
}

// Answers about the person's notes, and the plan for putting files away, are made from what files hold and are called.
// Neither may do anything: the answer is shown, and files move only after a yes on the page.
func TestWhatIsReadFromFilesDoesNothing(t *testing.T) {
	for _, f := range [][2]string{{"card.go", "askNotes"}, {"away.go", "planAway"}, {"away.go", "sortFiles"}} {
		l, ok := calls(t, f[0], f[1])
		if !ok {
			t.Errorf("%s: %s is not there, so this test no longer reads it", f[0], f[1])
		}
		for _, bad := range []string{"do", "startSteps", "question", "doStep", "startAny", "Ask", "Wait", "putAway", "Apply"} {
			if slices.Contains(l, bad) {
				t.Errorf("%s: %s calls %s", f[0], f[1], bad)
			}
		}
	}
}

// A button in a panel an AI drew may only do what runs without a yes anyway, or show a page.
func TestAPanelButtonDoesNothingThatAsks(t *testing.T) {
	if _, err := os.Stat("../panel.go"); errors.Is(err, fs.ErrNotExist) {
		t.Skip("no panels here")
	}
	l := keys(t, "panel.go", "panelActions")
	if len(l) == 0 {
		t.Fatal("panelActions is not there, so this test no longer reads it")
	}
	all := listed(t)
	for _, id := range l {
		if id != "page" && (!slices.Contains(atOnce, id) || all[id].level == "asks") {
			t.Errorf("a panel button may %q, which was not looked at", id)
		}
	}
}
