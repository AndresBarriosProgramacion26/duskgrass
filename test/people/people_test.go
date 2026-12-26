// Package people puts real people's words to the rules that answer with no AI. The words are Amazon's MASSIVE set
// (CC BY 4.0), 16,520 English requests that people wrote for a voice assistant, not for a PC. It is not part of the
// repository: MASSIVE=<folder>/en-US.jsonl go test ./test/people -v. Without that it does nothing.
package people

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"field/flow"
	"field/router"
)

type said struct{ Intent, Utt, Annot_utt string }

func load(t *testing.T) (l []said) {
	p := os.Getenv("MASSIVE")
	if p == "" {
		t.Skip("MASSIVE is not set")
	}
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for s := bufio.NewScanner(f); s.Scan(); {
		var x said
		if json.Unmarshal(s.Bytes(), &x) != nil {
			t.Fatal("not a line of MASSIVE")
		}
		l = append(l, x)
	}
	return l
}

// What the no-AI rules do with them. Every one that they act on is listed, to be read by a person.
func TestRules(t *testing.T) {
	names := router.Names{Modes: []string{"Work", "Learn", "Play"}, Apps: []string{"Spotify", "Notepad", "Discord", "Chrome", "Calculator", "Steam", "News", "Weather", "Music", "Radio", "Calendar", "Mail", "Maps"}, Games: []string{"Counter-Strike 2", "Chess", "Path of Exile 2"}}
	all, acted := load(t), []string{}
	for _, x := range all {
		if a, n, ok := router.Fixed(x.Utt, names); ok {
			acted = append(acted, fmt.Sprintf("%-22s %-7s %-12s %s", x.Intent, a, n, x.Utt))
		}
	}
	sort.Strings(acted)
	t.Logf("%d requests, the rules acted on %d:\n%s", len(all), len(acted), strings.Join(acted, "\n"))
}

var slot = regexp.MustCompile(`\[(time|date|general_frequency) : ([^\]]+)\]`)

// typed puts a voice transcript the way it is typed: "six thirty p. m." is "6:30 pm".
func typed(s string) string {
	s = strings.NewReplacer("p. m.", "pm", "a. m.", "am", "o'clock", "o'clock").Replace(s)
	w := strings.Fields(s)
	n := map[string]int{"one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10, "eleven": 11, "twelve": 12}
	m := map[string]string{"fifteen": "15", "thirty": "30", "forty-five": "45", "twenty": "20"}
	var out []string
	for i := 0; i < len(w); i++ {
		h, isHour := n[w[i]]
		if !isHour {
			out = append(out, w[i])
			continue
		}
		next := ""
		if i+1 < len(w) {
			next = w[i+1]
		}
		if v, ok := m[next]; ok && i+2 < len(w) && (w[i+2] == "am" || w[i+2] == "pm") {
			out = append(out, fmt.Sprintf("%d:%s", h, v))
			i++
		} else if next == "am" || next == "pm" || next == "o'clock" || len(out) > 0 && (out[len(out)-1] == "at" || out[len(out)-1] == "by") {
			out = append(out, fmt.Sprint(h))
		} else {
			out = append(out, w[i])
		}
	}
	return strings.Join(out, " ")
}

// Reminders: of those said as "remind me ...", how many are kept as a reminder, and of those with a time in them, how
// many get one. A time left standing in the words of a reminder is a time that was missed.
func TestReminders(t *testing.T) {
	for _, way := range []string{"as transcribed", "as typed"} {
		t.Run(way, func(t *testing.T) { reminders(t, way == "as typed") })
	}
}

func reminders(t *testing.T, type_ bool) {
	now := time.Date(2026, 12, 24, 11, 40, 0, 0, time.Local)
	total, kept, timed, got, partly := 0, 0, 0, 0, 0
	var not, missed, left, refused []string
	for _, x := range load(t) {
		if !regexp.MustCompile(`^(please |can you )?(remind me|reminder|don'?t let me forget)\b`).MatchString(x.Utt) {
			continue
		}
		if type_ {
			x.Utt, x.Annot_utt = typed(x.Utt), typed(x.Annot_utt)
		}
		total++
		slots := slot.FindAllStringSubmatch(x.Annot_utt, -1)
		r, ok, err := flow.Remind(x.Utt, now)
		if err != nil {
			refused = append(refused, x.Utt+" -> "+err.Error())
		}
		if !ok {
			not = append(not, x.Utt)
			continue
		}
		kept++
		if len(slots) == 0 || err != nil {
			continue
		}
		timed++
		stay := ""
		for _, s := range slots {
			if strings.Contains(strings.ToLower(r.Text), strings.ToLower(s[2])) {
				stay += " {" + s[2] + "}"
			}
		}
		line := fmt.Sprintf("%s -> %q %s %s", x.Utt, r.Text, r.At.Format("Mon 2 Jan 15:04"), r.Every)
		switch {
		case r.At.IsZero():
			missed = append(missed, line)
		case stay != "":
			partly++
			left = append(left, line+stay)
		default:
			got++
		}
	}
	t.Logf("said as a reminder: %d, kept: %d, with a time said: %d, time taken whole: %d, part left in the words: %d, no time set: %d, refused: %d", total, kept, timed, got, partly, len(missed), len(refused))
	for _, l := range []struct {
		name string
		l    []string
	}{{"NO TIME SET", missed}, {"PART LEFT", left}, {"NOT TAKEN", not}, {"REFUSED", refused}} {
		t.Logf("%s:\n%s", l.name, strings.Join(l.l, "\n"))
	}
}
