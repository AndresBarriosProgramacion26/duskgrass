//go:build windows

package main

// The map of everything for the page, for the AI in the ask box and for an AI that is plugged in.

import (
	"context"
	"net/http"
	"strings"
	"time"

	"field/atlas"
	"field/plug"
)

// mapRoom is how many letters of the map go to an AI: small enough for a small model to read the whole of it.
const mapRoom = 3500

type mapJoin struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
	How  string `json:"how,omitempty"`
}

type mapShown struct {
	ID      string        `json:"id"`
	Name    string        `json:"name"`
	Kind    string        `json:"kind"`
	Facts   []string      `json:"facts,omitempty"`
	State   string        `json:"state,omitempty"`
	Outside bool          `json:"outside,omitempty"`
	Path    []mapJoin     `json:"path"`             // the way down to here
	Counts  []atlas.Count `json:"counts,omitempty"` // of what is joined to it
	Stops   []mapJoin     `json:"stops,omitempty"`  // what goes if this goes
	Leans   []mapJoin     `json:"leans,omitempty"`  // what it needs
	Other   []mapJoin     `json:"other,omitempty"`  // joined in another way
	Holds   []mapJoin     `json:"holds,omitempty"`
	More    int           `json:"more,omitempty"` // left out of the lists
	Failed  []string      `json:"failed,omitempty"`
}

const mapList = 100

func showNode(m *atlas.Map, id string) (mapShown, bool) {
	n, ok := m.Node(id)
	if !ok {
		return mapShown{}, false
	}
	out := mapShown{ID: n.ID, Name: n.Name, Kind: n.Kind, Facts: n.Facts, State: n.State, Outside: n.Outside, Counts: m.Counts(id), Failed: m.Failed, Path: []mapJoin{}}
	join := func(id, how string) mapJoin {
		x, _ := m.Node(id)
		return mapJoin{x.ID, x.Name, x.Kind, how}
	}
	for x := n.In; x != ""; {
		p, _ := m.Node(x)
		out.Path = append([]mapJoin{{p.ID, p.Name, p.Kind, ""}}, out.Path...)
		x = p.In
	}
	listed := map[string]bool{id: true}
	add := func(to *[]mapJoin, id, how string) {
		switch {
		case listed[id]:
		case len(*to) >= mapList:
			out.More++
		default:
			listed[id] = true
			*to = append(*to, join(id, how))
		}
	}
	through := func(steps []atlas.Step, to *[]mapJoin) {
		for _, s := range steps {
			how := ""
			if s.Depth > 1 {
				x, _ := m.Node(s.From)
				how = "through " + x.Name
			}
			add(to, s.ID, how)
		}
	}
	through(m.Impact(id), &out.Stops)
	through(m.Behind(id), &out.Leans)
	from, to := m.Edges(id)
	for _, e := range from {
		add(&out.Other, e.To, strings.ReplaceAll(e.Rel, "-", " "))
	}
	for _, e := range to {
		add(&out.Other, e.From, "it "+strings.ReplaceAll(e.Rel, "-", " ")+" this")
	}
	for _, c := range m.Children(id) {
		add(&out.Holds, c.ID, "")
	}
	return out, true
}

func (h *hub) atlasRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /atlas", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			forgetMap()
			return
		}
		m := h.wholeMap(r.Context())
		if q := r.URL.Query().Get("q"); q != "" {
			found := []mapJoin{}
			for _, hit := range m.Find(q, 30) {
				n, _ := m.Node(hit.ID)
				found = append(found, mapJoin{n.ID, n.Name, n.Kind, strings.Join(m.Address(n.ID), " > ")})
			}
			give(w, map[string]any{"found": found}, nil)
			return
		}
		at := r.URL.Query().Get("at")
		if at == "" {
			at = atlas.Top
		}
		n, ok := showNode(m, at)
		if !ok {
			http.Error(w, "That is not on the map any more", 422)
			return
		}
		give(w, n, nil)
	})
}

// mapTool lets a plugged AI ask the map. What names the person is left out, and the person sees the lines before they go.
func (h *hub) mapTool() plug.Tool {
	return plug.Tool{Name: "map", Does: "Ask the map of this PC how things are joined: what needs, runs or talks to what, what stops if something is removed or switched off, which program is behind a port, what changed it. Ask with the names in your question. The owner sees the answer first and may say no",
		Takes: "the question, naming the things", Reads: true,
		Plan: plug.Share("Send this part of the map of your PC?", func(q string) ([]string, error) {
			if q = strings.TrimSpace(q); q == "" || len(q) > 500 {
				return nil, errUnknown
			}
			ctx, stop := context.WithTimeout(context.Background(), 30*time.Second)
			defer stop()
			m := h.wholeMap(ctx).Without()
			view, exact := m.IfGoes(q) // what stops if a thing goes is exact on the map
			if !exact {
				view = m.About(q, mapRoom)
			}
			if view == "" {
				view = "Nothing on the map has a name in that question"
			}
			return strings.Split(strings.TrimSpace(view), "\n"), nil
		})}
}
