package safety

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// A part that is Duskgrass's own code runs inside Duskgrass, so nothing can fence it in while it runs. What can be done is
// to read its file: what it plainly reaches for has to be in its declaration. This sees only what the file itself calls,
// not what a function in another file does for it.

// reaches is what a call or an import shows the file to need, and the entry of Touches that has to say so.
func reaches(f *ast.File) map[string]string {
	need := map[string]string{}
	for _, i := range f.Imports {
		switch p, _ := strconv.Unquote(i.Path.Value); p {
		case "os/exec":
			need["Run"] = "imports os/exec"
		case "net", "field/fetch":
			need["Net"] = "imports " + p
		case "field/clip":
			need["Uses"] = "imports field/clip"
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			if id, ok := x.Fun.(*ast.Ident); ok && slices.Contains([]string{"run", "open", "startApp", "startAny"}, id.Name) {
				need["Run"] = "calls " + id.Name
			}
		case *ast.SelectorExpr:
			if pkg, ok := x.X.(*ast.Ident); ok {
				if pkg.Name == "http" && slices.Contains([]string{"Get", "Post", "PostForm", "Head", "Client", "DefaultClient", "Transport", "NewRequest", "NewRequestWithContext"}, x.Sel.Name) {
					need["Net"] = "uses http." + x.Sel.Name
				}
				if pkg.Name == "windows" && x.Sel.Name == "ShellExecute" {
					need["Run"] = "calls windows.ShellExecute"
				}
			}
		}
		return true
	})
	return need
}

// said gives the entries written in every part.Touches{...} of the file.
func said(f *ast.File) (l []string) {
	ast.Inspect(f, func(n ast.Node) bool {
		c, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		if s, ok := c.Type.(*ast.SelectorExpr); !ok || s.Sel.Name != "Touches" {
			return true
		}
		for _, e := range c.Elts {
			if kv, ok := e.(*ast.KeyValueExpr); ok {
				if k, ok := kv.Key.(*ast.Ident); ok {
					l = append(l, k.Name)
				}
			}
		}
		return true
	})
	return l
}

// plugsIn says whether the file calls plugIn.
func plugsIn(f *ast.File) bool {
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "plugIn" {
				found = true
			}
		}
		return !found
	})
	return found
}

func TestAPartSaysWhatItsFileReachesFor(t *testing.T) {
	seen := 0
	for _, name := range sources(t) {
		f := file(t, name)
		if !plugsIn(f) {
			continue
		}
		seen++
		has := said(f)
		for entry, why := range reaches(f) {
			if !slices.Contains(has, entry) {
				t.Errorf("%s %s, but its part does not say %s", name, why, strings.ToLower(entry))
			}
		}
	}
	if seen == 0 {
		t.Skip("no parts here")
	}
}

// The test above is only worth something if it catches a part that says less than it does.
func TestAPartThatSaysTooLittleIsCaught(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "x.go", `package main
import ("os/exec"; "net/http")
var _ = plugIn(piece{Part: part.Part{Touches: &part.Touches{Uses: []string{"gpu"}}}})
func f() { exec.Command("x"); http.Get("https://example.com") }`, 0)
	if err != nil {
		t.Fatal(err)
	}
	need := reaches(f)
	if !plugsIn(f) || need["Run"] == "" || need["Net"] == "" || slices.Contains(said(f), "Net") {
		t.Error("it was not caught:", need, said(f))
	}
}
