package me

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWiki(t *testing.T) {
	root := t.TempDir()
	put := func(p, text string) {
		os.MkdirAll(filepath.Dir(filepath.Join(root, p)), 0o755)
		os.WriteFile(filepath.Join(root, p), []byte(text), 0o644)
	}
	for _, f := range []string{"made", "imported", "log"} {
		put(f+"/_hub.md", "hub")
		put(f+"/page.md", "---\ntitle: In "+f+"\n---\ntext")
	}
	put("loose/page.md", "no hub")
	put("imported/more/old.md", "old")
	put("imported/retired/gone.md", "gone")
	put("inbox.md", "# Inbox\n- one\n- two\n")
	put("lint/latest.md", "## broken link (0)\n\n- none\n\n## number reused (1)\n\n- a.md and b.md\n")
	l := Wiki(root)
	if len(l) != 1 || l[0].ID != "made/page" {
		t.Fatal(l)
	}
	for _, id := range []string{"imported/page", "log/page", "loose/page", "made/_hub", "made/../log/page"} {
		if OpenWiki(root, id) != nil {
			t.Error("opened", id)
		}
	}
	u := ToTidy(root)
	if u.Imported != 2 || u.Inbox != 2 || len(u.Findings) != 1 || u.Findings[0].Title != "number reused" {
		t.Fatalf("%+v", u)
	}
}
