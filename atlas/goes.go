package atlas

import (
	"regexp"
	"strings"
)

// "What goes if this goes" has an exact answer on the map, and a small model handed the list still drops a name from
// it. So code answers that question itself.
var (
	asksWhatGoes = regexp.MustCompile(`(?i)\b(if|can i|could i|is it safe to|can (this|it) be|get rid of|what depends on|what relies on)\b`)
	asksWhoNeeds = regexp.MustCompile(`(?i)(\b(what|which|name|every|any)\b[^.?!]*\bthat (needs?|depends? on|relies on)\b|^\s*what (needs|depends on|relies on)\b)`) // says it all by itself
	goingWords   = regexp.MustCompile(`(?i)\b(stops?|stopped|breaks?|disable[ds]?|remove[ds]?|uninstall(ed)?|delete[ds]?|lose|lost|goes|get rid of|affect(s|ed)?|switch(ed)? off|turn(ed)? off|depends on|relies on)\b`)
)

// IfGoes answers what stops or changes if the one thing named goes. It says no when the question is another one, or
// names none or several things.
func (m *Map) IfGoes(question string) (string, bool) {
	if !asksWhoNeeds.MatchString(question) && (!asksWhatGoes.MatchString(question) || !goingWords.MatchString(question)) {
		return "", false
	}
	hits := m.Find(question, 2)
	if len(hits) == 0 || hits[0].Score < 100 || len(hits) > 1 && hits[1].Score >= 100 {
		return "", false
	}
	n := m.nodes[hits[0].ID]
	out := []string{"If " + m.label(n.ID) + " goes:"}
	if steps := m.Impact(n.ID); len(steps) == 0 {
		out = append(out, "The map knows of nothing that would stop or change.")
	} else {
		out = append(out, m.list("These stop or change", steps, 60)...)
	}
	if len(m.Failed) > 0 {
		out = append(out, "Not read, so it may be missing here: "+strings.Join(m.Failed, ", "))
	}
	return strings.Join(out, "\n"), true
}
