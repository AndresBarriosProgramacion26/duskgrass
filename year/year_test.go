package year

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var zone = time.FixedZone("there", 19800)

func at(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, zone) }

func lines(t *testing.T, b *Book, now time.Time) []Line {
	t.Helper()
	l, err := b.Lines(now)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestADay(t *testing.T) {
	b := &Book{Path: filepath.Join(t.TempDir(), "year.json")}
	if !b.New() || len(lines(t, b, at(23, 9, 0))) != 0 {
		t.Fatal("it starts empty")
	}
	for i := range 8 {
		b.Here(at(23, 9, i), 15*time.Second)
	}
	b.Finished("r1", "  Price   list ", at(23, 10, 0))
	b.Finished("r1", "Price list", at(23, 11, 0))
	if err := b.Finished("r2", " ", at(23, 11, 0)); err == nil {
		t.Error("nothing is no flower")
	}
	b.Finished("r3", strings.Repeat("é", 300), at(23, 11, 0))
	if err := b.Save(at(23, 12, 0)); err != nil {
		t.Fatal(err)
	}
	l := lines(t, &Book{Path: b.Path}, at(23, 12, 0))
	if len(l) != 1 || l[0].Here != 120 || len(l[0].Did) != 2 || l[0].Did[0].Text != "Price list" || len([]rune(l[0].Did[1].Text)) != longest {
		t.Errorf("%+v", l)
	}
	j, _ := json.Marshal(l[0])
	if !strings.HasPrefix(string(j), `{"day":"2026-12-23","here":120,"did":[{"id":"r1","text":"Price list","at":`) {
		t.Error(string(j))
	}
	if !b.NotFinished("r1") || b.NotFinished("r1") || len(lines(t, b, at(23, 12, 0))[0].Did) != 1 {
		t.Error("taking a flower back")
	}
}

func TestOnlyAYearIsKept(t *testing.T) {
	b, now := &Book{Path: filepath.Join(t.TempDir(), "year.json")}, at(23, 9, 0)
	for i := range 500 {
		b.Here(now.AddDate(0, 0, -i), time.Hour)
	}
	if l := lines(t, b, now); len(l) != Keeps || l[0].On != "2025-12-24" || l[364].On != "2026-12-23" {
		t.Error(len(l), l[0].On)
	}
	b.Save(now)
	if len(b.Days) != Keeps {
		t.Error("older days are still in the file", len(b.Days))
	}
}

func TestDamagedIsLeftAlone(t *testing.T) {
	p := filepath.Join(t.TempDir(), "year.json")
	os.WriteFile(p, []byte(`{"days":`), 0o600)
	b := &Book{Path: p}
	b.Here(at(23, 9, 0), time.Minute)
	if b.Finished("a", "a", at(23, 9, 0)) == nil || b.New() {
		t.Error("a damaged record takes nothing new")
	}
	b.Save(at(23, 9, 0))
	if s, _ := os.ReadFile(p); string(s) != `{"days":` {
		t.Error("it was written over")
	}
	if b.Forget() != nil || b.New() || len(lines(t, &Book{Path: p}, at(23, 9, 0))) != 0 || b.Finished("a", "a", at(23, 9, 0)) != nil {
		t.Error("it can be emptied and goes on, and is not filled in again")
	}
}

func log(l ...any) string {
	var s strings.Builder
	for i := 0; i < len(l); i += 2 {
		fmt.Fprintf(&s, `<Event xmlns='http://schemas.microsoft.com/win/2004/08/events/event'><System><Provider Name='X' Guid='{1}'/><EventID Qualifiers='0'>%d</EventID><TimeCreated SystemTime='%s'/></System><EventData><Data>%d</Data></EventData></Event>`+"\n", l[i], l[i+1].(time.Time).UTC().Format("2006-01-02T15:04:05.0000000Z"), 13)
	}
	return s.String()
}

func TestTheDaysBefore(t *testing.T) {
	b, now := &Book{}, at(23, 12, 0)
	b.Finished("kept", "Kept", at(18, 12, 0))
	err := b.Before(log(
		6006, at(17, 23, 0), 13, at(17, 23, 1), // it was on before the log begins
		12, at(18, 8, 0), 13, at(18, 9, 0), // that day has something already
		12, at(19, 8, 0), 6005, at(19, 8, 1), 42, at(19, 10, 0), 107, at(19, 20, 0), 42, at(19, 21, 30),
		12, at(20, 22, 0), 13, at(21, 2, 0), // over midnight
		12, at(22, 9, 0), 12, at(22, 15, 0), 13, at(22, 16, 0), // the power went off in between
		12, at(23, 8, 0)), now)
	if err != nil {
		t.Fatal(err)
	}
	got := ""
	for _, l := range lines(t, b, now) {
		got += fmt.Sprint(l.On[8:], " ", l.Here/60, " ", l.Rough, ", ")
	}
	if got != "18 0 false, 19 210 true, 20 120 true, 21 120 true, 22 60 true, " {
		t.Error(got)
	}
	if b.Before("Access is denied.", now) != nil {
		t.Error("no log, no days")
	}
}
