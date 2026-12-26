package study

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"field/plug"
	"field/yes"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The topic here is made up.
const topic, skill = "Zorbian river trade", "Barge tolls"

func at(day int) time.Time { return time.Date(2027, 1, day, 12, 0, 0, 0, time.UTC) }

func answer(t *testing.T, path, result string, when time.Time) string {
	t.Helper()
	say, err := Record(path, topic, skill, result, when)
	if err != nil {
		t.Fatal(err)
	}
	return say
}

func TestLevelsAreEarned(t *testing.T) {
	path := filepath.Join(t.TempDir(), "me", "study.json")
	if _, err := Plan(path, topic, []Part{{Name: skill, Level: 9}}); err != nil {
		t.Fatal(err)
	}
	if say := answer(t, path, Right, at(1)); !strings.Contains(say, "level 3") {
		t.Fatal("the first questions place at most at 3, and one answer moves nothing:", say)
	}
	answer(t, path, Right, at(1))
	if say := answer(t, path, Right, at(1)); !strings.Contains(say, "level 3") {
		t.Fatal("level 4 on one day:", say)
	}
	if say := answer(t, path, Right, at(20)); !strings.Contains(say, "level 4") {
		t.Fatal("right on a second day:", say)
	}
	answer(t, path, Right, at(20))
	if say := answer(t, path, Right, at(20)); !strings.Contains(say, "level 4") {
		t.Fatal("level 5 without an edge case:", say)
	}
	if say := answer(t, path, Edge, at(20)); !strings.Contains(say, "level 5") {
		t.Fatal(say)
	}
}

func TestHelpAloneDoesNotCount(t *testing.T) {
	path := filepath.Join(t.TempDir(), "study.json")
	Plan(path, topic, []Part{{Name: skill}})
	for range 4 {
		if say := answer(t, path, Helped, at(1)); !strings.Contains(say, "level 0") || !strings.Contains(say, "worked example") {
			t.Fatal(say)
		}
	}
}

func TestMissesAndReviews(t *testing.T) {
	path := filepath.Join(t.TempDir(), "study.json")
	Plan(path, topic, []Part{{Name: skill, Level: 3}})
	answer(t, path, Right, at(1))
	if due, _ := Due(path, at(1)); len(due) != 0 {
		t.Fatal("due on the same day:", due)
	}
	if due, _ := Due(path, at(28)); len(due) != 1 || due[0] != topic+": "+skill {
		t.Fatal(due)
	}
	if say := answer(t, path, Wrong, at(28)); !strings.Contains(say, "level 2") || !strings.Contains(say, "narrower") {
		t.Fatal("a failed review lowers the level:", say)
	}
	answer(t, path, Wrong, at(28))
	if say := answer(t, path, Wrong, at(28)); !strings.Contains(say, "three misses") || !strings.Contains(say, "level 2") {
		t.Fatal(say)
	}
	if err := Clear(path); err != nil {
		t.Fatal(err)
	}
	if _, err := Record(path, topic, skill, Right, at(28)); err != errUnknown {
		t.Fatal("still there after Clear:", err)
	}
}

func TestAnAIIsAskedFirst(t *testing.T) {
	path := filepath.Join(t.TempDir(), "study.json")
	tools := map[string]plug.Tool{}
	for _, x := range Tools(func() string { return path }, func() error { return nil }) {
		tools[x.Name] = x
	}
	ai, other := plug.Caller{Name: "One"}, plug.Caller{Name: "Two"}
	plan := topic + " | " + skill + "; Salt=2"
	note := topic + " | " + skill + " | Right"
	if _, _, err := tools["study-answer"].Plan(ai, note); err != errAsk {
		t.Fatal("an answer was taken before a yes:", err)
	}
	q, run, err := tools["study-plan"].Plan(ai, plan)
	if err != nil || q == nil {
		t.Fatal("not asked:", err)
	}
	if due, _ := load(path); due != nil {
		t.Fatal("written before the yes")
	}
	if _, err := run(); err != nil { // the yes
		t.Fatal(err)
	}
	if q, _, _ := tools["study-plan"].Plan(ai, plan); q != nil {
		t.Fatal("asked twice about one topic")
	}
	if _, _, err := tools["study-answer"].Plan(ai, note); err != nil {
		t.Fatal(err)
	}
	if _, _, err := tools["study-answer"].Plan(other, note); err != errAsk {
		t.Fatal("another AI was let in by the first one's yes:", err)
	}
}

// The whole way an AI goes: it plugs in, is let in, and teaches. Both yeses come from a desk that stands in for the person.
func TestThroughThePlug(t *testing.T) {
	path := filepath.Join(t.TempDir(), "study.json")
	asked := 0
	desk := &yes.Desk{}
	desk.Show = func(l []yes.Question) {
		if len(l) > 0 {
			asked++
			go desk.Answer(l[len(l)-1].ID, true)
		}
	}
	hub := &plug.Hub{Questions: desk, Busy: func() error { return nil }, Tools: Tools(func() string { return path }, func() error { return nil })}
	web := httptest.NewServer(hub.Handler("key"))
	t.Cleanup(web.Close)
	file := filepath.Join(t.TempDir(), "plug.json")
	b, _ := json.Marshal(plug.Address{URL: web.URL, Key: "key"})
	os.WriteFile(file, b, 0o600)
	ctx, stop := context.WithCancel(context.Background())
	t.Cleanup(stop)
	near, far := mcp.NewInMemoryTransports()
	go plug.Bridge(ctx, file, "Test AI", far)
	s, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, near, nil)
	if err != nil {
		t.Fatal(err)
	}
	use := func(tool, arg string) string {
		args := map[string]any{}
		if arg != "" {
			args["name"] = arg
		}
		r, err := s.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil || r.IsError {
			t.Fatal(tool, err, r)
		}
		return r.Content[0].(*mcp.TextContent).Text
	}
	if !strings.Contains(use("study-method", ""), "Jane Street") {
		t.Fatal("the method or its licence is missing")
	}
	use("study-plan", topic+" | "+skill)
	if say := use("study-answer", topic+" | "+skill+" | wrong"); !strings.Contains(say, "worked example") {
		t.Fatal(say)
	}
	if asked != 2 {
		t.Fatal("asked", asked, "times, not once to let it in and once for the topic")
	}
}

// What a small model writes is read as far as it can be.
func TestReadPlan(t *testing.T) {
	name, l, err := readPlan(" Zorbian tolls |barge toll=3 reeds; salt = 2;")
	if err != nil || name != "Zorbian tolls" || len(l) != 2 || l[0] != (Part{Name: "barge toll=3 reeds"}) || l[1] != (Part{Name: "salt ", Level: 2}) {
		t.Fatal(name, l, err)
	}
	if _, _, err := readPlan("Zorbian tolls"); err != errName {
		t.Fatal(err)
	}
}

func TestPlacingAfterPlanning(t *testing.T) {
	path := filepath.Join(t.TempDir(), "study.json")
	Plan(path, topic, []Part{{Name: skill}})
	if got, _ := Plan(path, topic, []Part{{Name: skill, Level: 2}}); got.Skills[0].Level != 2 {
		t.Fatal("not placed:", got.Skills[0].Level)
	}
	answer(t, path, Right, at(1))
	if got, _ := Plan(path, topic, []Part{{Name: skill, Level: 3}}); got.Skills[0].Level != 2 {
		t.Fatal("a plan changed a level that answers had set:", got.Skills[0].Level)
	}
}
