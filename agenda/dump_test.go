package agenda

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestDump is the other half of test/agenda.py, which compares what Between gives with a second implementation.
func TestDump(t *testing.T) {
	dir := os.Getenv("AGENDA_DIR")
	if dir == "" {
		t.Skip("run by test/agenda.py")
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.ics"))
	if err != nil || len(files) == 0 {
		t.Fatal("no calendars", err)
	}
	from, to := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC)
	out := map[string]any{}
	for _, f := range files {
		b, _ := os.ReadFile(f)
		r, err := Between(b, from, to, time.UTC)
		if err != nil {
			t.Fatal(f, err)
		}
		l := [][3]any{}
		for _, e := range r.Events {
			if e.Days {
				l = append(l, [3]any{e.Title, e.Start.Format("2006-01-02"), e.End.Format("2006-01-02")})
			} else {
				l = append(l, [3]any{e.Title, e.Start.Unix(), e.End.Unix()})
			}
		}
		out[filepath.Base(f)] = map[string]any{"events": l, "left": r.Left}
	}
	j, _ := json.Marshal(out)
	if err := os.WriteFile(filepath.Join(dir, "go.json"), j, 0o600); err != nil {
		t.Fatal(err)
	}
}
