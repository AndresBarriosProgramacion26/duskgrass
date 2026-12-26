package me

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestMap(t *testing.T) {
	root := t.TempDir()
	put := func(p, text string) {
		os.MkdirAll(filepath.Dir(filepath.Join(root, p)), 0o755)
		os.WriteFile(filepath.Join(root, p), []byte(text), 0o644)
	}
	put("made/_hub.md", "[[made/one]] a hub is not a note")
	put("other/_hub.md", "hub")
	put("imported/_hub.md", "hub")
	put("imported/old.md", "[[made/one]]")
	put("made/one.md", "---\ntitle: One\nstatus: verified\nupdated: 2026-01-02\n---\n[[two]] [[two|again]] [[one]] [[gone]] [[imported/old]] [[twin]]")
	put("made/two.md", "[back](one.md) [far](../other/three.md#part) [web](https://example.com/x.md)")
	put("made/twin.md", "")
	put("other/three.md", "[[Made/One]]")
	put("other/twin.md", "")
	g := Map(root)
	var ids []string
	for _, n := range g.Notes {
		ids = append(ids, n.ID)
	}
	if !slices.Equal(ids, []string{"made/one", "made/twin", "made/two", "other/three", "other/twin"}) {
		t.Fatal(ids)
	}
	if n := g.Notes[0]; n.Title != "One" || !n.Checked || n.Topic != "made" || n.Updated != "2026-01-02" {
		t.Errorf("%+v", n)
	}
	if !slices.Equal(g.Links, [][2]int{{0, 2}, {2, 3}, {0, 3}}) {
		t.Error(g.Links)
	}
	if len(g.Topics) != 2 || g.Topics[0] != (Topic{"made", "Made", 3}) {
		t.Error(g.Topics)
	}
	if again := Map(root); again.Rev == "" || again.Rev != g.Rev {
		t.Error("rev moved", g.Rev, again.Rev)
	}
	put("made/twin.md", "now with [[one]]")
	if after := Map(root); after.Rev == g.Rev || len(after.Links) != 4 {
		t.Error("a change was missed", after.Links)
	}
	if e := Map(""); e.Rev != "" || e.Notes == nil || e.Links == nil {
		t.Errorf("%+v", e)
	}
}
