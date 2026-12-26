// Command atlasbench asks a model questions about a made-up PC two ways, and marks the answers by itself.
//
//	list: the lines of a flat listing that a keyword search finds, as far as the room goes.
//	all:  the whole flat listing.
//	map:  what package atlas hands over for the same question, in the same room as the search.
//
// The right answers come from how the PC was made up, not from the map. The questions are fixed by the seed.
//
//	go run ./test/atlasbench -model qwen3.5:9b -out results.jsonl
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"math/rand/v2"
	"net/http"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	"field/atlas"
)

// pc is the made-up PC. Nothing in it is anybody's.
type pc struct {
	nodes []atlas.Node
	edges []atlas.Edge
	name  map[string]string
}

func (p *pc) add(id, kind, name string, facts ...string) string {
	p.nodes = append(p.nodes, atlas.Node{ID: id, Kind: kind, Name: name, Facts: facts})
	p.name[id] = name
	return id
}

func (p *pc) join(from, rel, to string) {
	p.edges = append(p.edges, atlas.Edge{From: from, To: to, Rel: rel})
}

var first = strings.Fields("Amber Birch Cobalt Delta Ember Fern Garnet Harbor Indigo Juniper Kestrel Lumen Maple Nimbus Onyx Pebble Quartz Rowan Saffron Teal Umber Violet Willow Yarrow Zinc Coral Dune Flint Grove Heron")
var second = strings.Fields("Notes Studio Sync Player Mail Draw Ledger Vault Cast Desk Board Lens Forge Relay Mixer Planner Scan Chat Deck Atlas")

func made(seed uint64) *pc {
	r := rand.New(rand.NewPCG(seed, 7))
	p := &pc{name: map[string]string{}}
	used := map[string]bool{}
	fresh := func() string {
		for {
			n := first[r.IntN(len(first))] + " " + second[r.IntN(len(second))]
			if !used[n] {
				used[n] = true
				return n
			}
		}
	}
	var drives, services, accounts, programs []string
	for _, d := range []string{"System (C:)", "Projects (D:)", "Media (E:)", "Server (S:)"} {
		drives = append(drives, p.add("drive:"+d, "drive", d))
	}
	for i := range 24 {
		services = append(services, p.add(fmt.Sprintf("service:%d", i), "service", fresh()+" Service"))
		if i > 5 && r.IntN(2) == 0 { // some services stand on others
			p.join(services[i], atlas.Needs, services[r.IntN(i)])
		}
	}
	p.join(drives[3], atlas.Needs, services[2]) // the server drive is there only while its tunnel is
	for i := range 8 {
		mail := p.add(fmt.Sprintf("identity:%d", i%3), "identity", []string{"first@example.org", "second@example.org", "third@example.org"}[i%3])
		a := p.add(fmt.Sprintf("account:%d", i), "account", fresh()+" Account")
		p.join(a, atlas.SignsIn, mail)
		accounts = append(accounts, a)
	}
	port := 3000
	for i := range 60 {
		n := fresh()
		id := p.add(fmt.Sprintf("program:%d", i), "program", n, fmt.Sprintf("version %d.%d", 1+r.IntN(9), r.IntN(20)))
		programs = append(programs, id)
		exe := strings.ToLower(strings.ReplaceAll(n, " ", "")) + ".exe"
		var procs []string
		if r.IntN(2) == 0 {
			proc := p.add(fmt.Sprintf("process:%d", i), "process", exe, fmt.Sprintf("%d MB of memory", 20+r.IntN(900)))
			p.join(id, atlas.Runs, proc)
			procs = append(procs, proc)
		}
		if r.IntN(3) == 0 {
			p.join(id, atlas.Needs, services[r.IntN(len(services))])
		}
		if r.IntN(3) == 0 {
			p.join(id, atlas.StoredOn, drives[r.IntN(len(drives))])
		}
		if r.IntN(5) == 0 {
			p.join(id, atlas.SignsIn, accounts[r.IntN(len(accounts))])
		}
		if i > 8 && r.IntN(6) == 0 {
			p.join(id, atlas.Needs, programs[r.IntN(i)])
		}
		if len(procs) > 0 && r.IntN(3) == 0 {
			port += 7 + r.IntN(90)
			q := p.add(fmt.Sprintf("port:%d", port), "port", fmt.Sprintf("port %d", port))
			p.join(procs[0], atlas.Listens, q)
		}
	}
	return p
}

/* ---------- the truth, worked out from the made-up PC alone ---------- */

// stops is what stops if x goes: whatever needs it, signs in with it or is stored on it, and so on from those; the
// processes of a program that stops; and the ports of a process that stops.
func (p *pc) stops(x string) []string {
	seen := map[string]bool{x: true}
	for changed := true; changed; {
		changed = false
		for _, e := range p.edges {
			from, to := e.From, e.To
			if e.Rel == atlas.Runs || e.Rel == atlas.Listens {
				from, to = to, from
			}
			if seen[to] && !seen[from] {
				seen[from], changed = true, true
			}
		}
	}
	delete(seen, x)
	var out []string
	for id := range seen {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

func (p *pc) pick(ids []string, kind string) (out []string) {
	for _, id := range ids {
		if strings.HasPrefix(id, kind+":") {
			out = append(out, p.name[id])
		}
	}
	return out
}

type question struct {
	Kind, Text string
	Truth      []string
}

func (p *pc) questions(seed uint64, each int) (out []question) {
	r := rand.New(rand.NewPCG(seed, 11))
	of := func(kind string, ok func(id string) bool) (ids []string) {
		for _, n := range p.nodes {
			if n.Kind == kind && ok(n.ID) && !slices.Contains(ids, n.ID) {
				ids = append(ids, n.ID)
			}
		}
		r.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
		return ids[:min(each, len(ids))]
	}
	programsStopped := func(id string) []string { return p.pick(p.stops(id), "program") }
	for _, id := range of("service", func(id string) bool { return len(programsStopped(id)) > 0 }) {
		out = append(out, question{"stops", "If " + p.name[id] + " is switched off, which programs stop working?", programsStopped(id)})
	}
	for _, id := range of("port", func(string) bool { return true }) {
		var truth []string
		for _, e := range p.edges {
			if e.Rel == atlas.Listens && e.To == id {
				for _, f := range p.edges {
					if f.Rel == atlas.Runs && f.To == e.From {
						truth = append(truth, p.name[f.From])
					}
				}
			}
		}
		out = append(out, question{"port", "Which program is behind " + p.name[id] + "?", truth})
	}
	leans := func(x string) (ids []string) {
		for _, n := range p.nodes {
			if (n.Kind == "service" || n.Kind == "program" || n.Kind == "drive") && slices.Contains(p.stops(n.ID), x) {
				ids = append(ids, n.ID)
			}
		}
		return ids
	}
	for _, id := range of("program", func(id string) bool { return len(p.pick(leans(id), "service")) > 0 }) {
		out = append(out, question{"needs", "Which services does " + p.name[id] + " depend on, directly or through something else?", p.pick(leans(id), "service")})
	}
	for _, id := range of("identity", func(id string) bool { return len(programsStopped(id)) > 0 }) {
		out = append(out, question{"signin", "If I lose the address " + p.name[id] + ", which programs can no longer sign in or work?", programsStopped(id)})
	}
	for _, id := range of("service", func(id string) bool { return len(programsStopped(id)) == 0 }) {
		out = append(out, question{"none", "If " + p.name[id] + " is switched off, which programs stop working?", nil})
	}
	return out
}

/* ---------- the two things handed to the model ---------- */

var relWords = map[string]string{atlas.Runs: "runs", atlas.Needs: "needs", atlas.SignsIn: "signs in with", atlas.StoredOn: "is stored on", atlas.Listens: "is listening on"}

func (p *pc) flat() (out []string) {
	for _, n := range p.nodes {
		l := n.Kind + " " + n.Name
		if len(n.Facts) > 0 {
			l += ", " + strings.Join(n.Facts, ", ")
		}
		out = append(out, l)
	}
	for _, e := range p.edges {
		out = append(out, p.name[e.From]+" "+relWords[e.Rel]+" "+p.name[e.To])
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// search is the flat list's best: lines ranked by how many of the question's rarer words they hold.
func search(lines []string, q string, budget int) string {
	words := func(s string) []string {
		return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '@' || r == '.') })
	}
	count := map[string]int{}
	for _, l := range lines {
		for _, w := range words(l) {
			count[w]++
		}
	}
	score := func(l string) (s float64) {
		have := words(l)
		for _, w := range words(q) {
			w = strings.TrimRight(w, ".")
			if slices.Contains(have, w) {
				s += 1 / float64(count[w])
			}
		}
		return s
	}
	ranked := slices.Clone(lines)
	slices.SortStableFunc(ranked, func(a, b string) int {
		x, y := score(a), score(b)
		switch {
		case x > y:
			return -1
		case x < y:
			return 1
		}
		return 0
	})
	var b strings.Builder
	for _, l := range ranked {
		if score(l) == 0 || b.Len()+len(l)+1 > budget {
			break
		}
		b.WriteString(l + "\n")
	}
	return b.String()
}

const system = `You answer questions about one Windows PC from the facts given, and from nothing else. Reply with JSON only: {"names": [...]} holding the exact names that answer the question, or {"names": []} if the facts show that there are none.`

/* ---------- asking and marking ---------- */

type row struct {
	Q      int      `json:"q"`
	Kind   string   `json:"kind"`
	Arm    string   `json:"arm"`
	Got    []string `json:"got"`
	Truth  []string `json:"truth"`
	Right  bool     `json:"right"`
	Found  int      `json:"found"`
	Wrong  int      `json:"wrong"`
	Chars  int      `json:"chars"`
	Second int      `json:"seconds"`
}

func mark(got, truth []string) (right bool, found, wrong int) {
	norm := func(s string) string {
		s = strings.ToLower(strings.TrimSpace(s))
		if i := strings.Index(s, " ("); i > 0 {
			s = s[:i]
		}
		return strings.TrimPrefix(s, "program ")
	}
	want := map[string]bool{}
	for _, t := range truth {
		want[norm(t)] = true
	}
	seen := map[string]bool{}
	for _, g := range got {
		g = norm(g)
		if seen[g] {
			continue
		}
		seen[g] = true
		if want[g] {
			found++
		} else {
			wrong++
		}
	}
	return found == len(want) && wrong == 0, found, wrong
}

func ask(url, model, prompt string) ([]string, error) {
	body, _ := json.Marshal(map[string]any{"model": model, "stream": false, "think": false, "format": "json",
		"options":  map[string]any{"num_ctx": 8192, "temperature": 0, "seed": 1, "num_predict": 300},
		"messages": []map[string]string{{"role": "system", "content": system}, {"role": "user", "content": prompt}}})
	c := &http.Client{Timeout: 15 * time.Minute}
	res, err := c.Post(url+"/api/chat", "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var r struct {
		Message struct{ Content string }
		Error   string
	}
	if err := json.NewDecoder(res.Body).Decode(&r); err != nil {
		return nil, err
	}
	if r.Error != "" {
		return nil, fmt.Errorf("%s", r.Error)
	}
	var a struct{ Names []any }
	json.Unmarshal([]byte(r.Message.Content), &a) // an answer that can't be read names nothing
	var out []string
	for _, n := range a.Names {
		out = append(out, fmt.Sprint(n))
	}
	return out, nil
}

func main() {
	url := flag.String("url", "http://127.0.0.1:11500", "the model server")
	model := flag.String("model", "qwen3.5:9b", "the model")
	out := flag.String("out", "", "where the answers go; with none, only what would be asked is shown")
	seed := flag.Uint64("seed", 1, "which made-up PC")
	each := flag.Int("each", 6, "questions of each kind")
	budget := flag.Int("budget", 3500, "letters of facts given")
	which := flag.String("arms", "list,all,map", "what is handed to the model, to compare")
	flag.Parse()

	p := made(*seed)
	m := atlas.Join(atlas.Part{Nodes: p.nodes, Edges: p.edges})
	lines := p.flat()
	qs := p.questions(*seed, *each)
	arms := strings.Split(*which, ",")
	facts := func(arm, q string) string {
		switch arm {
		case "map":
			return m.About(q, *budget)
		case "all": // the whole listing, whatever its length
			return strings.Join(lines, "\n") + "\n"
		}
		return search(lines, q, *budget)
	}
	if *out == "" {
		n, e := m.Size()
		fmt.Println("nodes", n, "joins", e, "questions", len(qs), "list lines", len(lines))
		for i, q := range qs {
			if i%*each == 0 {
				for _, a := range arms {
					fmt.Printf("--- %s: %s %v\n%s\n", a, q.Text, q.Truth, facts(a, q.Text))
				}
			}
		}
		return
	}
	done := map[string]bool{}
	if b, err := os.ReadFile(*out); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			var r row
			if json.Unmarshal([]byte(l), &r) == nil {
				done[fmt.Sprint(r.Q, r.Arm)] = true
			}
		}
	}
	f, err := os.OpenFile(*out, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	for i, q := range qs {
		for _, arm := range arms {
			if done[fmt.Sprint(i, arm)] {
				continue
			}
			given := facts(arm, q.Text)
			began := time.Now()
			got, err := ask(*url, *model, "Facts:\n"+given+"\nQuestion: "+q.Text)
			if err != nil {
				fmt.Println(err)
				os.Exit(1)
			}
			r := row{Q: i, Kind: q.Kind, Arm: arm, Got: got, Truth: q.Truth, Chars: len(given), Second: int(time.Since(began).Seconds())}
			r.Right, r.Found, r.Wrong = mark(got, q.Truth)
			b, _ := json.Marshal(r)
			f.Write(append(b, '\n'))
			fmt.Println(string(b))
		}
	}
}
