//go:build windows

package main

import (
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"field/blocks"
	"field/records"
	"field/yes"
)

/* Lists of the person's own, kept and asked about in the ask box with no AI. The rules are in package records. */

var ownLists = sync.OnceValue(func() *records.Book { return &records.Book{Path: data("lists.jsonl")} })

var tables atomic.Int32

// table shows rows as one of Duskgrass's own panels, or says they are hidden.
func (h *hub) table(title string, columns []string, rows [][]string) *answer {
	h.mu.Lock()
	hidden := h.set.Hide
	h.mu.Unlock()
	if hidden {
		return &answer{Action: "answer", Say: "Details are hidden"}
	}
	id := "l" + strconv.Itoa(int(tables.Add(1)))
	h.send("panel", panelNews{ID: id, Panel: blocks.Panel{Title: title, Blocks: []blocks.Block{{Type: "table", Columns: columns, Rows: rows}}}, Done: true, By: "Duskgrass"})
	return &answer{Action: "show", ID: id}
}

var (
	newList    = regexp.MustCompile(`(?i)^(?:make|start|create|new) (?:me )?(?:a |an )?(?:new )?list(?: of| called| for|:)? ([\p{L}\p{N}][\p{L}\p{N} ]{1,29})$`)
	addTo      = regexp.MustCompile(`(?i)^add to (.{2,40}?)\s*:\s*(.+)$`)
	changeIn   = regexp.MustCompile(`(?i)^change (.+?) in (.{2,40}?)\s*:\s*(.+)$`)
	removeFrom = regexp.MustCompile(`(?i)^(?:remove|delete) (.+) from (.+)$`)
	removeList = regexp.MustCompile(`(?i)^(?:remove|delete) (?:the |my )?list (.+)$`)
	showList   = regexp.MustCompile(`(?i)^show (?:me )?(.+?)(?: list)?$`)
	allLists   = regexp.MustCompile(`(?i)^(?:show )?(?:me )?(?:all )?my lists\??$`)
	linkedTo   = regexp.MustCompile(`(?i)^(?:what(?:'s| is) linked to|what links to) (.+?)\??$`)
	comingUp   = regexp.MustCompile(`(?i)^(?:what(?:'s| is) )?coming up(?: in my lists)?\??$`)
	undoList   = regexp.MustCompile(`(?i)^undo (?:the |my )?(?:last )?list(?: change)?$`)
)

// listNames are the lists there are, or none while details are hidden.
func (h *hub) listNames() []string {
	h.mu.Lock()
	hidden := h.set.Hide
	h.mu.Unlock()
	all, err := ownLists().Read()
	if hidden || err != nil || all.Lists == nil {
		return []string{}
	}
	return all.Lists
}

// listsSaid answers the words about lists, and is nil for any other words. Only words that name a list that is there
// are taken, apart from the ones that make one.
func (h *hub) listsSaid(q string) *answer {
	say := func(s string) *answer { return &answer{Action: "answer", Say: s} }
	failed := func(err error) *answer { return say(err.Error()) }
	now := time.Now()
	book := ownLists()
	all, err := book.Read()
	if err != nil {
		return nil // every other request still works; the words about lists say why when a change is tried
	}
	ask := func(title, button string, lines []string, run func() error) *answer {
		if _, err := questions.Ask(yes.Question{Title: title, Lines: lines, Yes: button, Done: "Removed"}, run); err != nil {
			return failed(err)
		}
		return say("Answer the question first")
	}
	if m := newList.FindStringSubmatch(q); m != nil {
		name := strings.ToLower(strings.TrimSpace(m[1]))
		if l, ok := all.List(name); ok {
			return say("You already have the list " + l)
		}
		if err := book.Make(name); err != nil {
			return failed(err)
		}
		return say("Made the list " + name + ". Add to it like this: add to " + name + ": Laptop, ends 1 March 2027, from Harbor Electronics")
	}
	if len(all.Lists) == 0 {
		return nil
	}
	if m := addTo.FindStringSubmatch(q); m != nil {
		list, ok := all.List(m[1])
		if !ok {
			return nil
		}
		name, fields, err := records.Words(m[2], now)
		if err != nil {
			return failed(err)
		}
		if len(all.Find(list, name)) > 0 {
			return say(name + " is already in " + list + ". To change it: change " + name + " in " + list + ": …")
		}
		if err := book.Put(records.Record{List: list, Name: name, Fields: fields}); err != nil {
			return failed(err)
		}
		return say("Added " + name + " to " + list + ". “Undo list change” takes it back")
	}
	if m := changeIn.FindStringSubmatch(q); m != nil {
		list, ok := all.List(m[2])
		if !ok {
			return nil
		}
		found := all.Find(list, m[1])
		if len(found) != 1 {
			return say(oneOf(m[1], found))
		}
		_, fields, err := records.Words(found[0].Name+", "+m[3], now)
		if err != nil {
			return failed(err)
		}
		if err := book.Put(records.Record{List: list, Name: found[0].Name, Fields: fields}); err != nil {
			return failed(err)
		}
		return say("Changed " + found[0].Name + ". “Undo list change” takes it back")
	}
	if m := removeList.FindStringSubmatch(q); m != nil {
		list, ok := all.List(m[1])
		if !ok {
			return nil
		}
		return ask("Remove the list "+list+"?", "Remove it", []string{strconv.Itoa(len(all.In(list))) + " in it go with it", "“Undo list change” brings it back"},
			func() error { return ownLists().DropList(list) })
	}
	if m := removeFrom.FindStringSubmatch(q); m != nil {
		list, ok := all.List(m[2])
		if !ok {
			return nil
		}
		found := all.Find(list, m[1])
		if len(found) != 1 {
			return say(oneOf(m[1], found))
		}
		name := found[0].Name
		lines := []string{}
		for _, r := range all.Linked(name) {
			lines = append(lines, r.Name+" in "+r.List+" names it")
		}
		if n := len(lines) - 6; n > 0 {
			lines = append(lines[:6], "And "+strconv.Itoa(n)+" more name it")
		}
		return ask("Remove "+name+" from "+list+"?", "Remove it", append(lines, "“Undo list change” brings it back"),
			func() error { return ownLists().Drop(list, name) })
	}
	if undoList.MatchString(q) {
		if len(questions.Open()) > 0 { // a removal still being asked about is not a change yet, and Undo would take the one before it
			return say("Answer the question first")
		}
		if err := book.Undo(); err != nil {
			return failed(err)
		}
		return say("Undone")
	}
	if allLists.MatchString(q) {
		rows := [][]string{}
		for _, l := range all.Lists {
			rows = append(rows, []string{l, strconv.Itoa(len(all.In(l)))})
		}
		return h.table("Your lists", []string{"List", "In it"}, rows)
	}
	if m := showList.FindStringSubmatch(q); m != nil {
		if list, ok := all.List(m[1]); ok {
			return h.showRecords(list, all.In(list))
		}
		return nil
	}
	if m := linkedTo.FindStringSubmatch(q); m != nil {
		if len(all.Find("", m[1])) == 0 && len(all.Linked(m[1])) == 0 {
			return nil
		}
		rows := [][]string{}
		for _, r := range all.Linked(m[1]) {
			rows = append(rows, []string{r.Name, r.List})
		}
		if len(rows) == 0 {
			return say("Nothing in your lists names " + m[1])
		}
		return h.table("Linked to "+m[1], []string{"Name", "List"}, rows)
	}
	if comingUp.MatchString(q) {
		rows := [][]string{}
		for _, d := range all.Coming(now, 90) {
			rows = append(rows, []string{d.On.Format("2 Jan 2006"), d.Record.Name, d.Field, d.Record.List})
		}
		if len(rows) == 0 {
			return say("No dates in your lists in the next 90 days")
		}
		return h.table("Coming up", []string{"When", "What", "Date of", "List"}, rows)
	}
	return nil
}

func oneOf(said string, found []records.Record) string {
	if len(found) == 0 {
		return "I don't find " + said
	}
	l := []string{}
	for _, r := range found {
		l = append(l, r.Name)
	}
	return "Which one? " + strings.Join(l, ", ")
}

// showRecords shows a list: the name, and the three details most of its records have.
func (h *hub) showRecords(list string, in []records.Record) *answer {
	if len(in) == 0 {
		return &answer{Action: "answer", Say: "Nothing in " + list + " yet"}
	}
	count := map[string]int{}
	for _, r := range in {
		for k := range r.Fields {
			count[k]++
		}
	}
	fields := []string{}
	for k := range count {
		fields = append(fields, k)
	}
	slices.SortFunc(fields, func(a, b string) int {
		if count[a] != count[b] {
			return count[b] - count[a]
		}
		return strings.Compare(a, b)
	})
	more := ""
	if len(fields) > 3 {
		fields, more = fields[:3], " (more details than fit: "+strings.Join(fields[3:], ", ")+")"
	}
	rows := [][]string{}
	for _, r := range in {
		row := []string{r.Name}
		for _, f := range fields {
			row = append(row, r.Fields[f])
		}
		rows = append(rows, row)
	}
	return h.table(list+more, append([]string{"name"}, fields...), rows)
}

var toldDay string // only the rules' goroutine touches it

// datesNear tells, once on the day, of each date in a list that is a week away or today.
func (h *hub) datesNear(now time.Time) {
	day := now.Format("2006-01-02")
	if now.Hour() < 9 || toldDay == day {
		return
	}
	path := data("lists-told.txt")
	if b, err := os.ReadFile(path); err == nil && string(b) == day {
		toldDay = day
		return
	}
	all, err := ownLists().Read()
	if err != nil {
		return
	}
	toldDay = day
	for _, d := range all.Coming(now, 7) {
		switch d.On.Format("2006-01-02") {
		case day:
			h.waitsNow("Today: " + d.Record.Name + ", " + d.Field + " (" + d.Record.List + ")")
		case now.AddDate(0, 0, 7).Format("2006-01-02"):
			h.waitsNow("In a week: " + d.Record.Name + ", " + d.Field + " (" + d.Record.List + ")")
		}
	}
	os.WriteFile(path, []byte(day), 0o600)
}
