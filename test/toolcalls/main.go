// Command toolcalls measures how well a model on this computer picks Duskgrass's actions. It reads the action list and
// the rules from the source, so what is measured is what the program sends, and asks the model through the same code.
//
//	go run ./test/toolcalls -model qwen3.5:9b test/toolcalls/dev.jsonl
//
// Each line of a case file: {"id", "kind", "say", "before": {"asked","said"}, "want": [["action name-pattern", …], …]}.
// want lists the plans that count as right; a name pattern is a regular expression for the whole name, any case.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"field/chain"
	"field/correct"
	"field/local"
)

// text works out a string made of literals and known constants.
func text(e ast.Expr, known map[string]string) (string, bool) {
	switch x := e.(type) {
	case *ast.BasicLit:
		s, err := strconv.Unquote(x.Value)
		return s, err == nil
	case *ast.Ident:
		s, ok := known[x.Name]
		return s, ok
	case *ast.BinaryExpr:
		a, ok := text(x.X, known)
		b, ok2 := text(x.Y, known)
		return a + b, ok && ok2
	}
	return "", false
}

type action struct{ id, words string }

func source() (actions []action, head, tail string) {
	known := map[string]string{}
	parse := func(name string) *ast.File {
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			panic(err)
		}
		return f
	}
	for _, name := range []string{"act.go", "parts.go"} { // the order the list has in the program
		f := parse(name)
		ast.Inspect(f, func(n ast.Node) bool {
			if v, ok := n.(*ast.ValueSpec); ok && len(v.Values) == 1 {
				if s, ok := text(v.Values[0], known); ok {
					known[v.Names[0].Name] = s
				}
			}
			l, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			var a action
			for _, e := range l.Elts {
				if kv, ok := e.(*ast.KeyValueExpr); ok {
					if k, ok := kv.Key.(*ast.Ident); ok && (k.Name == "id" || k.Name == "words") {
						s, _ := text(kv.Value, known)
						if k.Name == "id" {
							a.id = s
						} else {
							a.words = s
						}
					}
				}
			}
			if a.id != "" && a.words != "" {
				actions = append(actions, a)
			}
			return true
		})
	}
	ast.Inspect(parse("ask.go"), func(n ast.Node) bool {
		s, ok := n.(*ast.AssignStmt)
		if !ok || len(s.Lhs) == 0 {
			return true
		}
		if id, ok := s.Lhs[0].(*ast.Ident); ok && id.Name == "rules" {
			if t, ok := text(s.Rhs[0], known); ok {
				if s.Tok == token.DEFINE {
					head = t
				} else if s.Tok == token.ADD_ASSIGN {
					tail += t
				}
			}
		}
		return true
	})
	return actions, head, tail
}

var (
	modes = []string{"Work", "Study", "Gaming"}
	games = []string{"Counter-Strike 2", "Path of Exile 2", "Rainbow Six Siege", "Example Quest"}
	apps  = []string{"Zen", "Notepad", "Spotify", "Discord", "Steam", "Visual Studio Code", "OBS Studio", "VLC", "Telegram", "Obsidian", "Paint", "Calculator", "Blender", "Slack", "WhatsApp", "PowerToys", "GIMP", "Audacity"}
)

const now = "Now it is Thursday 24 December, 14:10. The mode is Work. The sound is at 40.\n"

// prompt is the rules, the offered actions and the shape of the answer.
func prompt() (string, []string, json.RawMessage) {
	actions, rules, tail := source()
	join := func(l []string) string { return strings.Join(l, ", ") }
	fill := strings.NewReplacer("{modes}", join(modes), "{apps}", join(apps), "{games}", join(games), "{business}", "", "{personal}", "", "{server}", "", "{added}", "")
	var ids []string
	for _, a := range actions {
		if a.id == "added-tool" { // offered only when tool servers were added
			continue
		}
		rules, ids = rules+a.id+": "+fill.Replace(a.words)+"\n", append(ids, a.id)
	}
	rules += fill.Replace(tail)
	ids = append(ids, "page", "show", "answer", "none")
	enum, _ := json.Marshal(ids)
	return rules, ids, json.RawMessage(`{"type":"object","properties":{"steps":{"type":"array","minItems":1,"maxItems":5,"items":{"type":"object","properties":{"action":{"type":"string","enum":` + string(enum) + `},"name":{"type":"string"}},"required":["action","name"]}},"say":{"type":"string"}},"required":["steps","say"]}`)
}

type Case struct {
	ID     string                        `json:"id"`
	Kind   string                        `json:"kind"`
	Say    string                        `json:"say"`
	Before *struct{ Asked, Said string } `json:"before"`
	Want   [][]string                    `json:"want"`
}

type step struct{ Action, Name string }

// score says whether the right actions were picked, and whether their names are right too.
func score(want [][]string, got []step) (tool, detail bool) {
	for _, plan := range want {
		if len(plan) != len(got) {
			continue
		}
		t, d := true, true
		for i, w := range plan {
			action, pattern, _ := strings.Cut(w, " ")
			if got[i].Action != action {
				t = false
				break
			}
			switch action { // the program does not read these names
			case "answer", "none", "show", "mute", "unmute", "lock", "sleep", "restart", "shut-down", "sign-out", "bin-empty":
			default:
				d = d && regexp.MustCompile(`(?is)^\s*(?:`+pattern+`)\s*$`).MatchString(got[i].Name)
			}
		}
		if t {
			tool, detail = true, detail || d
		}
	}
	return tool, detail
}

func main() {
	model := flag.String("model", "qwen3.5:9b", "the model Ollama has")
	address := flag.String("address", "", "where Ollama listens, if not the usual place")
	verbose := flag.Bool("v", false, "show every answer")
	kept := flag.String("kept", "", "replay the corrected requests kept in this file against the rules")
	asked := flag.Bool("ask", false, "with -kept, ask the model again instead of replaying what it chose then")
	flag.Parse()
	ctx := context.Background()
	if *kept != "" && !*asked {
		os.Exit(replay(*kept, func(c correct.Case) ([]correct.Step, error) { return c.Wrong, nil }))
	}
	ai, err := local.Find(ctx, local.Own{Address: *address, Model: *model})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var in, out int
	ai.Spent = func(u local.Use) { in, out = in+u.In, out+u.Out }
	rules, ids, schema := prompt()
	if *kept != "" {
		os.Exit(replay(*kept, func(c correct.Case) ([]correct.Step, error) {
			said, err := ai.Chat(ctx, rules, now+c.Say, schema, 6144)
			var reply struct{ Steps []correct.Step }
			if err == nil {
				err = json.Unmarshal([]byte(said), &reply)
			}
			return reply.Steps, err
		}))
	}
	type sum struct{ n, tool, detail, unread int }
	kinds, all := map[string]*sum{}, &sum{}
	var order []string
	var took time.Duration
	for _, file := range flag.Args() {
		f, err := os.Open(file)
		if err != nil {
			panic(err)
		}
		for s := bufio.NewScanner(f); s.Scan(); {
			var c Case
			if strings.TrimSpace(s.Text()) == "" {
				continue
			}
			if err := json.Unmarshal(s.Bytes(), &c); err != nil {
				panic(c.ID + " " + err.Error())
			}
			var before []chain.Turn
			if c.Before != nil {
				before = []chain.Turn{{Asked: c.Before.Asked, Said: c.Before.Said}}
			}
			began := time.Now()
			said, err := ai.Chat(ctx, rules, now+c.Say, schema, 6144, before...)
			took += time.Since(began)
			var reply struct{ Steps []step }
			if err == nil {
				err = json.Unmarshal([]byte(said), &reply)
			}
			tool, detail := false, false
			if err == nil {
				tool, detail = score(c.Want, reply.Steps)
				for _, x := range reply.Steps {
					if !slices.Contains(ids, x.Action) {
						tool, detail = false, false
					}
				}
			}
			k := kinds[c.Kind]
			if k == nil {
				k = &sum{}
				kinds[c.Kind], order = k, append(order, c.Kind)
			}
			for _, x := range []*sum{k, all} {
				x.n++
				if tool {
					x.tool++
				}
				if detail {
					x.detail++
				}
				if err != nil {
					x.unread++
				}
			}
			if *verbose || !detail {
				fmt.Printf("%-5s tool=%v detail=%v %q -> %s %v\n", c.ID, tool, detail, c.Say, strings.Join(strings.Fields(said), " "), errText(err))
			}
		}
		f.Close()
	}
	for _, k := range order {
		x := kinds[k]
		fmt.Printf("%-10s %2d cases, right action %2d, right action and details %2d, unreadable %d\n", k, x.n, x.tool, x.detail, x.unread)
	}
	fmt.Printf("%-10s %2d cases, right action %2d, right action and details %2d, unreadable %d\n", "all", all.n, all.tool, all.detail, all.unread)
	fmt.Printf("%.1f s a request, %d tokens read and %d written a request, %d letters of rules, %d actions\n",
		took.Seconds()/float64(max(all.n, 1)), in/max(all.n, 1), out/max(all.n, 1), len(rules), len(ids))
}

// replay checks that no kept correction comes back: what was wrong then must not run unasked now.
func replay(path string, chose func(correct.Case) ([]correct.Step, error)) int {
	cases, err := correct.List(path)
	if err == nil && len(cases) == 0 {
		err = fmt.Errorf("no cases in %s", path)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	bad := 0
	for _, c := range cases {
		got, err := chose(c)
		ran := correct.Failed(c, got)
		if err != nil || len(ran) > 0 {
			bad++
			fmt.Printf("fails %q (%s) %s %s\n", c.Say, c.How, strings.Join(ran, ", "), errText(err))
		}
	}
	fmt.Printf("%d kept, %d fail\n", len(cases), bad)
	return min(bad, 1)
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return "[" + err.Error() + "]"
}
