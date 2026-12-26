package atlas

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

/* Code on the map: folder > file > function, with what calls what. Go is read by its own parser. JavaScript,
   TypeScript and Python are read for what they define and import. No text of any file goes on the map. */

const (
	mostFiles = 3000
	mostSize  = 1 << 20
)

var (
	jsDef    = regexp.MustCompile(`(?m)^\s*(?:export\s+)?(?:default\s+)?(?:async\s+)?(?:function\s*\*?\s*|class\s+)([A-Za-z_$][\w$]*)`)
	jsImport = regexp.MustCompile(`(?m)^\s*import[^'"\n]*['"](\.[^'"\n]+)['"]`)
	pyDef    = regexp.MustCompile(`(?m)^\s*(?:async\s+)?(?:def|class)\s+([A-Za-z_]\w*)`)
)

// Code reads the projects in the given folders, each under its own name.
func Code(projects map[string]string) Source {
	return Func("code", func(ctx context.Context) (Part, error) {
		var p Part
		files := 0
		for name, root := range projects {
			if _, err := os.Stat(root); err != nil {
				continue
			}
			codeOf(ctx, &p, name, root, &files)
		}
		return p, ctx.Err()
	})
}

func codeOf(ctx context.Context, p *Part, project, root string, files *int) {
	top := "code:" + project
	p.Nodes = append(p.Nodes, Node{ID: top, Kind: "code", Name: project, In: "code"})
	folders := map[string]bool{".": true}
	var folder func(rel string) string
	folder = func(rel string) string {
		if rel == "." {
			return top
		}
		id := top + "/" + rel
		if !folders[rel] {
			folders[rel] = true
			p.Nodes = append(p.Nodes, Node{ID: id, Kind: "code", Name: path.Base(rel), In: folder(path.Dir(rel))})
		}
		return id
	}
	funcs := map[string]map[string]string{} // by package folder, the functions by name
	type call struct{ from, dir, name string }
	var calls []call
	filepath.WalkDir(root, func(at string, d fs.DirEntry, err error) error {
		if err != nil || ctx.Err() != nil || *files >= mostFiles {
			return nil
		}
		n := d.Name()
		if d.IsDir() {
			if at != root && (strings.HasPrefix(n, ".") || n == "node_modules" || n == "vendor" || n == "dist" || n == "build") {
				return filepath.SkipDir
			}
			return nil
		}
		ext := filepath.Ext(n)
		if ext != ".go" && ext != ".js" && ext != ".ts" && ext != ".py" || strings.HasSuffix(n, ".min.js") {
			return nil
		}
		if i, err := d.Info(); err != nil || !i.Mode().IsRegular() || i.Size() > mostSize {
			return nil
		}
		text, err := os.ReadFile(at)
		if err != nil {
			return nil
		}
		*files++
		rel, _ := filepath.Rel(root, at)
		rel = filepath.ToSlash(rel)
		dir, id := path.Dir(rel), top+"/"+rel
		p.Nodes = append(p.Nodes, Node{ID: id, Kind: "code", Name: n, In: folder(dir)})
		define := func(name, shown string) string {
			fid := id + "#" + shown
			p.Nodes = append(p.Nodes, Node{ID: fid, Kind: "code", Name: shown, In: id, Also: []string{name}})
			return fid
		}
		switch ext {
		case ".go":
			f, err := parser.ParseFile(token.NewFileSet(), rel, text, parser.SkipObjectResolution)
			if err != nil {
				return nil
			}
			if funcs[dir] == nil {
				funcs[dir] = map[string]string{}
			}
			for _, decl := range f.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok {
					continue
				}
				name, shown := fn.Name.Name, fn.Name.Name
				if fn.Recv != nil && len(fn.Recv.List) == 1 {
					t := fn.Recv.List[0].Type
					if s, ok := t.(*ast.StarExpr); ok {
						t = s.X
					}
					if i, ok := t.(*ast.Ident); ok {
						shown = i.Name + "." + name
					}
				}
				from := define(name, shown)
				if fn.Recv == nil {
					funcs[dir][name] = from
				}
				if fn.Body != nil {
					ast.Inspect(fn.Body, func(x ast.Node) bool {
						if c, ok := x.(*ast.CallExpr); ok {
							if i, ok := c.Fun.(*ast.Ident); ok {
								calls = append(calls, call{from, dir, i.Name})
							}
						}
						return true
					})
				}
			}
		case ".py":
			for _, m := range pyDef.FindAllStringSubmatch(string(text), 200) {
				define(m[1], m[1])
			}
		default:
			for _, m := range jsDef.FindAllStringSubmatch(string(text), 200) {
				define(m[1], m[1])
			}
			for _, m := range jsImport.FindAllStringSubmatch(string(text), 200) {
				to := path.Join(dir, m[1])
				if path.Ext(to) == "" {
					to += ext
				}
				p.Edges = append(p.Edges, Edge{From: id, To: top + "/" + to, Rel: Needs})
			}
		}
		return nil
	})
	if *files >= mostFiles {
		p.Nodes = append(p.Nodes, Node{ID: top, Kind: "code", Name: project, Facts: []string{"cut off at " + strconv.Itoa(mostFiles) + " files"}})
	}
	for _, c := range calls {
		if to := funcs[c.dir][c.name]; to != "" {
			p.Edges = append(p.Edges, Edge{From: c.from, To: to, Rel: Needs})
		}
	}
}
