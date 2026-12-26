package footprint

import (
	"context"
	"fmt"
	"time"

	"field/atlas"
)

/* The profile's place on the map: the area "you", private all the way down. A node holds a name and what is wrong, never
   a password, a number or a letter's words. */

// Source gives the map what load reads. It changes nothing.
func Source(load func() (Profile, error)) atlas.Source {
	return atlas.Func("you", func(context.Context) (atlas.Part, error) {
		p, err := load()
		if err != nil {
			return atlas.Part{}, err
		}
		return p.Map(time.Now()), nil
	})
}

// Map is the profile as nodes and joins.
func (p Profile) Map(now time.Time) (m atlas.Part) {
	seen := map[string]bool{}
	accounts := map[string]bool{}
	for _, a := range p.Accounts {
		n := atlas.Node{ID: "account:" + a.ID, Kind: "account", Name: a.Name, In: "you", Private: true}
		accounts[a.ID] = true
		if a.Site != "" && a.Site != a.Name {
			n.Also = []string{a.Site}
			n.Facts = append(n.Facts, "site: "+a.Site)
		}
		switch {
		case a.State == Gone:
			n.State = "gone"
		case a.Breached != "" || a.Shared > 0 || a.Weak:
			n.State, n.Load = "needs_you", 0.5
		default:
			n.State = "ok"
		}
		if a.State != Gone {
			if a.Breached != "" {
				n.Facts, n.Load = append(n.Facts, "the site lost passwords on "+a.Breached), 1
			}
			if a.Shared > 0 {
				n.Facts = append(n.Facts, fmt.Sprintf("password also used on %d other sites", a.Shared))
			}
			if a.Weak {
				n.Facts = append(n.Facts, "weak password")
			}
			if a.State == Leave {
				n.Facts = append(n.Facts, "the owner wants it gone")
			}
			if e, ok := Lookup(a.Site); ok && e.Page != "" {
				n.Action = "you-close"
			}
		}
		m.Nodes = append(m.Nodes, n)
		if a.Login != "" {
			id := "identity:" + key(a.Login)
			if !seen[id] {
				seen[id] = true
				m.Nodes = append(m.Nodes, atlas.Node{ID: id, Kind: "identity", Name: a.Login, In: "you", Private: true})
			}
			m.Edges = append(m.Edges, atlas.Edge{From: n.ID, To: id, Rel: atlas.SignsIn})
		}
	}
	for _, r := range p.Requests {
		n := atlas.Node{ID: "request:" + r.ID, Kind: "request", Name: "Delete request to " + r.Name, In: "you", At: r.Made, Private: true}
		if r.Kind == "access" {
			n.Name = "Data request to " + r.Name
		}
		if accounts[r.Account] {
			n.In = "account:" + r.Account
		}
		switch {
		case r.Done:
			n.State = "ok"
		case r.Late(now):
			n.State, n.Load, n.Facts = "needs_you", 0.7, []string{"no answer by " + r.Due().Format("2 January 2006")}
		case !r.Sent.IsZero():
			n.State, n.Facts = "asked", []string{"an answer is due by " + r.Due().Format("2 January 2006")}
		default:
			n.Facts = []string{"written, not marked as sent"}
		}
		m.Nodes = append(m.Nodes, n)
	}
	return m
}
