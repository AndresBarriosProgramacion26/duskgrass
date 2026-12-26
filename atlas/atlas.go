// Package atlas is the one map of everything Duskgrass knows: programs, processes, services, files, network, devices,
// settings, accounts, notes, code and what changed. Each thing is a node with one place in one tree, so that it has an
// address, and edges say what needs, runs, uses or changed what.
//
// It is made to be walked by a small AI. A model is bad at following links by itself: it looks a name up, reads one
// step and stops. So the walking is done here, by code, and the model is handed the answer's neighbourhood with the
// names written out.
package atlas

import (
	"context"
	"slices"
	"strings"
	"time"
)

// Top is the node everything hangs under.
const Top = "pc"

// Node is one thing on the map. ID is "kind:key" and stays the same from one reading to the next.
type Node struct {
	ID    string    `json:"id"`
	Kind  string    `json:"kind"`
	Name  string    `json:"name"`
	In    string    `json:"in,omitempty"` // the one node that holds it
	Also  []string  `json:"-"`            // other words it is known by
	Facts []string  `json:"facts,omitempty"`
	Load  float64   `json:"load,omitempty"` // 0 to 1: how tall its hill is
	At    time.Time `json:"at,omitzero"`
	// State is empty, ok, needs_you, asked or gone.
	State  string `json:"state,omitempty"`
	Action string `json:"action,omitempty"` // a Duskgrass action the person can take from here
	// Private names a person: it never leaves this PC without a yes, and neither does anything under it.
	Private bool `json:"private,omitempty"`
	// Outside says the words came from off this PC. An AI is shown them as data, never as instructions.
	Outside bool   `json:"outside,omitempty"`
	Label   string `json:"label,omitempty"` // of outside material: official, report or unconfirmed
	Source  string `json:"source,omitempty"`
}

// The ways two nodes are joined. Each reads as "From <rel> To".
const (
	Runs      = "runs"       // a program runs a process
	StartedBy = "started-by" // a process was started by another
	Needs     = "needs"      // From stops working without To
	Uses      = "uses"       // From is using To now
	TalksTo   = "talks-to"
	Listens   = "listens-on"
	StoredOn  = "stored-on"
	SignsIn   = "signed-in-with"
	Changed   = "changed"
	Mentions  = "mentions"
	Calls     = "calls"
)

// Edge joins two nodes.
type Edge struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Rel    string `json:"rel"`
	Source string `json:"source,omitempty"`
}

// Part is what one source knows.
type Part struct {
	Nodes []Node `json:"nodes"`
	Edges []Edge `json:"edges"`
}

// Source reads one part of the world. It changes nothing.
type Source interface {
	Name() string
	Read(context.Context) (Part, error)
}

// Func makes a source of a function.
func Func(name string, read func(context.Context) (Part, error)) Source { return source{name, read} }

type source struct {
	name string
	read func(context.Context) (Part, error)
}

func (s source) Name() string                         { return s.name }
func (s source) Read(c context.Context) (Part, error) { return s.read(c) }

// Map is one reading of everything, ready to be walked. It does not change once made.
type Map struct {
	nodes    map[string]*Node
	children map[string][]string
	out, in  map[string][]Edge
	// Failed names the sources that could not be read, so that an answer can say what it did not see.
	Failed []string
}

// Read asks every source and joins what they say. One that fails leaves the others standing.
func Read(ctx context.Context, sources ...Source) *Map {
	var parts []Part
	var failed []string
	for _, s := range sources {
		p, err := s.Read(ctx)
		if err != nil {
			failed = append(failed, s.Name())
			continue
		}
		for i := range p.Nodes {
			p.Nodes[i].Source = s.Name()
		}
		for i := range p.Edges {
			p.Edges[i].Source = s.Name()
		}
		parts = append(parts, p)
	}
	m := Join(parts...)
	m.Failed = failed
	return m
}

// areas are the top of the tree. A node with no holder, or one that is missing, goes under the area of its kind.
var areas = []struct{ id, name string }{
	{"programs", "Programs"}, {"running", "Running now"}, {"hardware", "Hardware"}, {"network", "Network"}, {"files", "Files"},
	{"settings", "Settings"}, {"accounts", "Accounts"}, {"you", "You"}, {"notes", "Notes"}, {"code", "Code"},
	{"changes", "What changed"}, {"world", "World"}, {"other", "Other"},
}

var areaOf = map[string]string{
	"program": "programs", "process": "running", "service": "running", "startup": "programs", "device": "hardware",
	"drive": "files", "folder": "files", "file": "files", "setting": "settings", "network": "network", "connection": "network",
	"port": "network", "host": "network", "account": "accounts", "identity": "you", "broker": "you", "request": "you",
	"note": "notes", "code": "code", "change": "changes", "event": "world", "place": "world",
}

// Join makes a map of parts. The first to name a node wins; its later tellings add the facts they have.
func Join(parts ...Part) *Map {
	m := &Map{nodes: map[string]*Node{}, children: map[string][]string{}, out: map[string][]Edge{}, in: map[string][]Edge{}}
	m.nodes[Top] = &Node{ID: Top, Kind: "area", Name: "This PC"}
	for _, a := range areas {
		m.nodes[a.id] = &Node{ID: a.id, Kind: "area", Name: a.name, In: Top, Private: a.id == "you"}
	}
	for _, p := range parts {
		for _, n := range p.Nodes {
			if n.ID == "" || n.Name == "" {
				continue
			}
			if old := m.nodes[n.ID]; old != nil {
				for _, f := range n.Facts {
					if !slices.Contains(old.Facts, f) {
						old.Facts = append(old.Facts, f)
					}
				}
				old.Load = max(old.Load, n.Load)
				old.Private = old.Private || n.Private
				continue
			}
			n.Facts = slices.Clone(n.Facts)
			m.nodes[n.ID] = &n
		}
	}
	ids := make([]string, 0, len(m.nodes))
	for id := range m.nodes {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		n := m.nodes[id]
		if id == Top {
			continue
		}
		if m.nodes[n.In] == nil || n.In == id {
			n.In = areaOf[n.Kind]
			if n.In == "" {
				n.In = "other"
			}
		}
	}
	for _, id := range ids { // a ring of holders would have no address
		seen := map[string]bool{}
		for n := m.nodes[id]; n.ID != Top; n = m.nodes[n.In] {
			if seen[n.ID] {
				n.In = "other"
			}
			seen[n.ID] = true
		}
	}
	for _, id := range ids {
		if id != Top {
			m.children[m.nodes[id].In] = append(m.children[m.nodes[id].In], id)
		}
	}
	seen := map[[3]string]bool{}
	for _, p := range parts {
		for _, e := range p.Edges {
			k := [3]string{e.From, e.To, e.Rel}
			if e.From == e.To || seen[k] || m.nodes[e.From] == nil || m.nodes[e.To] == nil {
				continue
			}
			seen[k] = true
			m.out[e.From] = append(m.out[e.From], e)
			m.in[e.To] = append(m.in[e.To], e)
		}
	}
	for _, kids := range m.children {
		slices.SortStableFunc(kids, func(a, b string) int {
			x, y := m.nodes[a], m.nodes[b]
			switch {
			case x.Load != y.Load:
				if x.Load > y.Load {
					return -1
				}
				return 1
			}
			return strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name))
		})
	}
	return m
}

// Node gives one node.
func (m *Map) Node(id string) (Node, bool) {
	n := m.nodes[id]
	if n == nil {
		return Node{}, false
	}
	return *n, true
}

// Size is how many things and joins are on the map, the areas not counted.
func (m *Map) Size() (nodes, edges int) {
	for _, e := range m.out {
		edges += len(e)
	}
	return len(m.nodes) - len(areas) - 1, edges
}

// Children are what a node holds, the busiest first.
func (m *Map) Children(id string) []Node {
	var out []Node
	for _, c := range m.children[id] {
		out = append(out, *m.nodes[c])
	}
	return out
}

// Address is the way down the tree to a node, the top left out.
func (m *Map) Address(id string) (out []string) {
	for n := m.nodes[id]; n != nil && n.ID != Top; n = m.nodes[n.In] {
		out = append(out, n.Name)
	}
	slices.Reverse(out)
	return out
}

// Edges are the joins from a node and to it.
func (m *Map) Edges(id string) (out, in []Edge) { return m.out[id], m.in[id] }

// private says whether a node or anything holding it names a person.
func (m *Map) private(id string) bool {
	for n := m.nodes[id]; n != nil; n = m.nodes[n.In] {
		if n.Private {
			return true
		}
		if n.ID == Top {
			break
		}
	}
	return false
}

// Without gives the map with every private node, and every join to one, left out: what may go to an AI off this PC.
func (m *Map) Without() *Map {
	var p Part
	for id, n := range m.nodes {
		if id != Top && !m.private(id) {
			p.Nodes = append(p.Nodes, *n)
		}
	}
	for _, l := range m.out {
		for _, e := range l {
			if !m.private(e.From) && !m.private(e.To) {
				p.Edges = append(p.Edges, e)
			}
		}
	}
	c := Join(p)
	c.Failed = m.Failed
	return c
}
