package world

import (
	"context"
	"strings"

	"field/atlas"
)

/* The world's part of the one map: world > region > event. Every event keeps its source, time and label and is marked as
   outside, so that whatever walks the map shows its words as data and never takes them as instructions. Nothing here is
   written into the record of this PC. */

// Name is the source's name on the map.
func (s *Store) Name() string { return "world" }

// Read gives what was last read from the feeds. It asks nobody: walking the map never reaches the internet.
func (s *Store) Read(context.Context) (atlas.Part, error) { return onMap(s.View().Items), nil }

var _ atlas.Source = (*Store)(nil)

// region is the country a line is about. An agency's own position is often "40 km S of Somewhere, Japan".
func region(i Item) string {
	p := i.Place
	if at := strings.LastIndex(p, ","); at >= 0 {
		p = p[at+1:]
	}
	p = strings.TrimSpace(p)
	if c, ok := named[strings.ToLower(p)]; ok {
		return c
	}
	if name, _, ok := where(p, ""); ok {
		return name
	}
	return "Elsewhere"
}

func onMap(items []Item) (p atlas.Part) {
	regions := map[string]int{} // to its node
	for _, i := range items {
		r := region(i)
		rid := "world:region/" + strings.ToLower(r)
		at, ok := regions[r]
		if !ok {
			at = len(p.Nodes)
			regions[r] = at
			p.Nodes = append(p.Nodes, atlas.Node{ID: rid, Kind: "place", Name: r, In: "world"})
		}
		n := &p.Nodes[at]
		n.Load = min(1, n.Load+.1+i.Weight*.3)
		facts := []string{"from " + i.Source, i.Kind}
		if len(i.Also) > 0 {
			facts = append(facts, "also told by "+strings.Join(i.Also, ", "))
		}
		p.Nodes = append(p.Nodes, atlas.Node{ID: "world:event/" + i.ID, Kind: "event", Name: i.Title, In: rid,
			Facts: facts, Load: i.Weight, At: i.At, Outside: true, Label: i.Label})
	}
	return p
}
