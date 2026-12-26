// Package flow keeps what a day hangs together by: what waits on the person, what they asked to be reminded of, and the thing
// they do for a set time. It reads plain sentences without any AI, and it only keeps a small file of its own.
package flow

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

/* Times as people say them. An hour without AM or PM is the next one that comes, or on another day the likely one. */

var errPassed = errors.New("That time has passed already")

const (
	days  = `monday|tuesday|wednesday|thursday|friday|saturday|sunday`
	mons  = `january|february|march|april|may|june|july|august|september|october|november|december|jan|feb|mar|apr|jun|jul|aug|sept|sep|oct|nov|dec`
	count = `(?:\d+(?:\.\d+)?|half an|half a|an|a|one|two|three|four|five|six|seven|eight|nine|ten|fifteen|twenty|thirty|forty|forty[- ]five|sixty|ninety)`
	unit  = `(?:hours?|hrs?|h|minutes?|mins?|m|days?|weeks?)`
	long  = count + `\s*` + unit + `(?:(?:\s+and)?\s+a\s+half|(?:\s+and)?\s*` + count + `\s*` + unit + `)?`
	hour  = `(?:\d{1,2}(?:[:.]\d{2})?\s*(?:am|pm|a\.m\.|p\.m\.)|\d{1,2}[:.]\d{2}|noon|midnight)`
	part  = `(?:morning|afternoon|evening|night)`
)

// each kind of time, in the order they are looked for; the first group is what it says
var kinds = []struct {
	name string
	re   string
}{
	{"in", `in\s+(` + long + `)(?:\s+time)?`},
	{"every", `every\s+(month\s+on\s+the\s+\d{1,2}(?:st|nd|rd|th)|year\s+on\s+\d{1,2}(?:st|nd|rd|th)\s+(?:` + mons + `)|` + someDays + `|day|weekday|week|month|year|morning|evening|` + days + `)`},
	{"clock", `(?:at|by)\s+(` + hour + `|\d{1,2})(?:\s*o'?clock)?`},
	{"clock", `(` + hour + `)`},
	{"tomorrow", `(tomorrow(?:\s+` + part + `)?)`},
	{"today", `(today|tonight|this\s+` + part + `|in the (?:morning|afternoon|evening))`},
	{"weekday", `(?:on\s+|next\s+|this\s+)?((?:` + days + `)(?:\s+` + part + `)?)`},
	{"date", `(?:on\s+)?(?:the\s+)?(\d{1,2}(?:st|nd|rd|th)?\s+(?:of\s+)?(?:` + mons + `))`},
	{"date", `(?:on\s+)?((?:` + mons + `)\s+\d{1,2}(?:st|nd|rd|th)?)`},
	{"date", `on\s+the\s+(\d{1,2}(?:st|nd|rd|th))`},
	{"months", `(?:in|after)\s+(` + count + `\s+months?)`},
	{"months", `(next month)`},
	{"clock", `(\d{1,2}(?:[:.]\d{2})?)\s*o'?clock`},
	{"weekend", `(?:(?:on|at|over)\s+)?(?:(?:this|the)\s+)?(weekend)`},
}
var heads, tails []*regexp.Regexp

func init() {
	for _, k := range kinds {
		heads = append(heads, regexp.MustCompile(`(?i)^`+k.re+`(?:[\s,]+|$)`))
		tails = append(tails, regexp.MustCompile(`(?i)(?:^|[\s,]+)`+k.re+`[.!?]*$`))
	}
}

var numbers = map[string]float64{"half an": .5, "half a": .5, "an": 1, "a": 1, "one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10,
	"fifteen": 15, "twenty": 20, "thirty": 30, "forty": 40, "forty five": 45, "forty-five": 45, "sixty": 60, "ninety": 90}
var oneLong = regexp.MustCompile(`(?i)(` + strings.Replace(count, `half an|half a|an|a|one|two|three|four|five|six|seven|eight|nine|ten|fifteen|twenty|thirty|forty|forty[- ]five`, `half an|half a|an|a|one|two|three|four|five|six|seven|eight|nine|ten|fifteen|twenty|thirty|forty[- ]five|forty`, 1) + `)\s*(` + unit + `)\b`)
var wholeLong = regexp.MustCompile(`(?i)^` + long + `$`)

// Long reads a length of time such as "an hour and a half", "1.5 hours" or "1h 30m".
func Long(s string) (time.Duration, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if !wholeLong.MatchString(s) {
		return 0, false
	}
	var d, last time.Duration
	for _, m := range oneLong.FindAllStringSubmatch(strings.ReplaceAll(s, "a half", ""), -1) {
		n, ok := numbers[m[1]]
		if !ok {
			n, _ = strconv.ParseFloat(m[1], 64)
		}
		last = time.Minute
		switch m[2][0] {
		case 'h':
			last = time.Hour
		case 'd':
			last = 24 * time.Hour
		case 'w':
			last = 7 * 24 * time.Hour
		}
		if n > 1000 {
			return 0, false
		}
		d += time.Duration(n * float64(last))
	}
	if strings.HasSuffix(s, "a half") {
		d += last / 2
	}
	return d, d > 0
}

type said struct {
	in    time.Duration
	h, m  int
	clock bool
	exact bool // it says AM or PM, or the 24 hour clock does
	day   time.Time
	part  string
	every string
}

func (s *said) take(kind, v string, now time.Time) bool {
	v = strings.Join(strings.Fields(strings.ToLower(v)), " ")
	date := func(add int) time.Time {
		return time.Date(now.Year(), now.Month(), now.Day()+add, 0, 0, 0, 0, now.Location())
	}
	last := v[strings.LastIndex(v, " ")+1:]
	if slices.Contains([]string{"morning", "afternoon", "evening", "night", "tonight"}, last) {
		if s.part != "" {
			return false
		}
		s.part = strings.TrimPrefix(last, "to")
	}
	switch kind {
	case "in":
		d, ok := Long(v)
		if !ok || s.in != 0 {
			return false
		}
		s.in = d
	case "every":
		if s.every != "" {
			return false
		}
		s.every = v
		if v == "morning" || v == "evening" {
			s.every = "day"
		}
		switch w := strings.Fields(v); {
		case strings.HasPrefix(v, "month on"):
			s.every = "month " + strconv.Itoa(dayNumber(w[len(w)-1]))
		case strings.HasPrefix(v, "year on"):
			s.every = fmt.Sprintf("year %02d-%02d", monthOf(w[len(w)-1]), dayNumber(w[len(w)-2]))
		case strings.ContainsAny(v, ", ") && weekday(v) >= 0: // several days, however they are joined
			s.every = strings.Join(strings.FieldsFunc(strings.ReplaceAll(v, " and ", ","), func(r rune) bool { return r == ',' || r == ' ' }), ",")
		}
	case "clock":
		if s.clock {
			return false
		}
		return s.setClock(v)
	case "tomorrow":
		if !s.day.IsZero() {
			return false
		}
		s.day = date(1)
	case "today":
		if !s.day.IsZero() && v != "in the "+last {
			return false
		}
		if v == "in the morning" && s.day.IsZero() && now.Hour() >= 9 {
			s.day = date(1)
		} else if s.day.IsZero() {
			s.day = date(0)
		}
	case "weekday":
		if !s.day.IsZero() {
			return false
		}
		s.day = date((weekday(v)-int(now.Weekday())+6)%7 + 1)
	case "date":
		if !s.day.IsZero() {
			return false
		}
		n, _ := strconv.Atoi(regexp.MustCompile(`\d+`).FindString(v))
		mon := 0
		for _, w := range strings.Fields(v) {
			if i := strings.Index("janfebmaraprmayjunjulaugsepoctnovdec", w[:min(3, len(w))]); len(w) >= 3 && w[0] > '9' && i >= 0 && i%3 == 0 {
				mon = i/3 + 1
			}
		}
		var d time.Time
		for k := 0; k <= 8; k++ { // the next year that has that date: 29 February can be years away
			d = time.Date(now.Year()+k, time.Month(mon), n, 0, 0, 0, 0, now.Location())
			if d.Day() == n && !d.Before(date(0)) {
				break
			}
		}
		if mon == 0 { // "on the 25th": the next one there is
			for k := 0; k < 3; k++ {
				d = time.Date(now.Year(), now.Month()+time.Month(k), n, 0, 0, 0, 0, now.Location())
				if d.Day() == n && !d.Before(date(0)) {
					break
				}
			}
		}
		if d.Day() != n { // 31 June
			return false
		}
		s.day = d
	case "months":
		if !s.day.IsZero() {
			return false
		}
		n := 1
		if w := strings.Fields(v); w[0] != "next" {
			if x, ok := numbers[strings.Join(w[:len(w)-1], " ")]; ok {
				n = int(x)
			} else {
				n, _ = strconv.Atoi(w[0])
			}
		}
		if n < 1 || n > 120 {
			return false
		}
		s.day = onDay(now.Year(), now.Month()+time.Month(n), now.Day(), 0, 0, now.Location())
	case "weekend":
		if !s.day.IsZero() {
			return false
		}
		if now.Weekday() == time.Sunday {
			s.day = date(0)
		} else {
			s.day = date(int(time.Saturday - now.Weekday()))
		}
	}
	return true
}

func weekday(v string) int {
	for i, d := range []string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"} {
		if strings.HasPrefix(v, d) {
			return i
		}
	}
	return -1
}

func (s *said) setClock(v string) bool {
	v = strings.ReplaceAll(strings.ReplaceAll(v, " ", ""), ".m.", "m")
	switch v {
	case "noon":
		s.h, s.clock, s.exact = 12, true, true
		return true
	case "midnight":
		s.h, s.clock, s.exact = 24, true, true
		return true
	}
	half := ""
	if strings.HasSuffix(v, "am") || strings.HasSuffix(v, "pm") {
		half, v = v[len(v)-2:], v[:len(v)-2]
	}
	a, b, _ := strings.Cut(strings.ReplaceAll(v, ".", ":"), ":")
	h, err := strconv.Atoi(a)
	m := 0
	if b != "" {
		m, _ = strconv.Atoi(b)
	}
	if err != nil || h > 23 || m > 59 || half != "" && (h < 1 || h > 12) {
		return false
	}
	if half != "" {
		h %= 12
		if half == "pm" {
			h += 12
		}
	}
	s.h, s.m, s.clock, s.exact = h, m, true, half != "" || h == 0 || h > 12
	return true
}

var usual = map[string]int{"morning": 9, "afternoon": 14, "evening": 18, "night": 20, "": 9}

// at gives the moment that was meant.
func (s *said) at(now time.Time) (time.Time, error) {
	if s.in != 0 {
		return now.Add(s.in).Round(time.Minute), nil
	}
	if s.every != "" {
		from := s.day
		if from.IsZero() {
			from = now
		}
		switch s.every { // which day of the week, month or year is taken from the day given, or today
		case "week":
			s.every = strings.ToLower(from.Weekday().String())
		case "month":
			s.every = "month " + strconv.Itoa(from.Day())
		case "year":
			s.every = fmt.Sprintf("year %02d-%02d", from.Month(), from.Day())
		}
	}
	if s.every != "" && s.day.IsZero() {
		s.day = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		h, m := s.likely() // only its hour and minute, so that a day without that time does not move the others
		return Next(s.every, time.Date(2000, 1, 1, h, m, 0, 0, time.UTC), now), nil
	}
	if s.day.IsZero() {
		if !s.clock {
			return time.Time{}, nil
		}
		for d := 0; d < 3; d++ {
			for _, h := range []int{s.h, s.h + 12} {
				if h != s.h && (s.exact || s.h > 12) {
					continue
				}
				if t := time.Date(now.Year(), now.Month(), now.Day()+d, h, s.m, 0, 0, now.Location()); t.After(now) {
					return t, nil
				}
			}
		}
	}
	today := s.day.YearDay() == now.YearDay() && s.day.Year() == now.Year()
	h, m := s.likely()
	on := func(h int) time.Time {
		return time.Date(s.day.Year(), s.day.Month(), s.day.Day(), h, m, 0, 0, now.Location())
	}
	t := on(h)
	if today && !s.clock && s.part == "" {
		if t = on(18); !t.After(now) {
			t = now.Add(time.Hour).Truncate(time.Minute)
		}
	} else if today && s.clock && !s.exact && s.part == "" {
		if t = on(s.h); !t.After(now) && s.h <= 12 {
			t = on(s.h%12 + 12)
		}
	} else if today && !s.clock && !t.After(now) {
		t = now.Add(time.Hour).Truncate(time.Minute)
	}
	if !t.After(now) {
		return time.Time{}, errPassed
	}
	return t, nil
}

func (s *said) likely() (h, m int) {
	if !s.clock {
		return usual[s.part], 0
	}
	h = s.h
	if !s.exact {
		switch {
		case s.part == "morning":
			h %= 12
		case s.part == "" && h < 7, s.part != "" && h < 12:
			h += 12
		}
	}
	return h, s.m
}

func fits(every string, t time.Time) bool {
	if strings.Contains(every, ",") {
		return slices.ContainsFunc(strings.Split(every, ","), func(d string) bool { return fits(d, t) })
	}
	switch every {
	case "day":
		return true
	case "weekday":
		return t.Weekday() != time.Saturday && t.Weekday() != time.Sunday
	}
	return weekday(every) == int(t.Weekday())
}

// Next is the first time after now that a repeated reminder comes, at the same hour as t. For one that comes every so
// many days, t also holds the day it last came, which the count goes on from.
func Next(every string, t, now time.Time) time.Time {
	var n time.Time
	var mon, day, span int
	if _, err := fmt.Sscanf(every, "days %d", &span); err == nil && span > 0 {
		for n = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, now.Location()); !n.After(now); {
			n = time.Date(n.Year(), n.Month(), n.Day()+span, t.Hour(), t.Minute(), 0, 0, now.Location())
		}
		return n
	}
	if _, err := fmt.Sscanf(every, "month %d", &day); err == nil {
		for k := range 3 {
			if n = onDay(now.Year(), now.Month()+time.Month(k), day, t.Hour(), t.Minute(), now.Location()); n.After(now) {
				break
			}
		}
		return n
	}
	if _, err := fmt.Sscanf(every, "year %d-%d", &mon, &day); err == nil {
		for k := range 3 {
			if n = onDay(now.Year()+k, time.Month(mon), day, t.Hour(), t.Minute(), now.Location()); n.After(now) {
				break
			}
		}
		return n
	}
	for d := range 9 { // each day from the clock time asked for, so a day without that time moves only itself
		n = time.Date(now.Year(), now.Month(), now.Day()+d, t.Hour(), t.Minute(), 0, 0, now.Location())
		if n.After(now) && fits(every, n) {
			break
		}
	}
	return n
}

var (
	thanks  = regexp.MustCompile(`(?i)[\s,]+please[.!?]*$`)
	everyOf = regexp.MustCompile(`(?i)\b(?:everyday|daily)(\s+(?:at|by)\b|[.!?]*$)`)
	after   = regexp.MustCompile(`(?i)\bafter(\s+` + long + `[.!?]*)$`)
	soWeek  = regexp.MustCompile(`(?i)\bnext week([.!?]*)$`)
)

var everySoOften = regexp.MustCompile(`(?i)\b(?:every\s+(other|second|two|three|four|five|six|[2-9]|[1-5]\d)\s+(days?|weeks?|` + days + `)s?|every\s+fortnight|fortnightly)\b`)

// apartBy takes "every two days", "every other friday" or "fortnightly" apart: the sentence with the plain repeat in
// its place, which is read for when it first comes, and how many days lie between.
func apartBy(q string) (string, int) {
	m := everySoOften.FindStringSubmatchIndex(q)
	if m == nil {
		return q, 0
	}
	n, unit := 2, "week"
	if m[2] >= 0 {
		unit = strings.ToLower(q[m[4]:m[5]])
		switch w := strings.ToLower(q[m[2]:m[3]]); w {
		case "other", "second":
		default:
			if n, _ = strconv.Atoi(clockNumber(w, "")); n < 2 {
				return q, 0
			}
		}
	}
	plain, between := "every day", n
	switch {
	case weekday(unit) >= 0:
		plain, between = "every "+unit, 7*n
	case strings.HasPrefix(unit, "week"):
		plain, between = "every week", 7*n
	}
	return q[:m[0]] + plain + q[m[1]:], between
}

// asTyped puts other ways of saying a time into the ones read below.
func asTyped(q string) string {
	q = thanks.ReplaceAllString(q, "")
	q = everyOf.ReplaceAllString(q, "every day$1")
	for _, w := range swaps {
		q = w.re.ReplaceAllStringFunc(q, func(found string) string { return w.with(w.re.FindStringSubmatch(found)) })
	}
	q = after.ReplaceAllString(q, "in$1")
	return soWeek.ReplaceAllString(q, "in 1 week$1")
}

var repeats = regexp.MustCompile(`(?i)\bevery\b`)
var remindMe = regexp.MustCompile(`(?i)^(?:please\s+)?(?:can you\s+)?(?:remind me|reminder|don'?t let me forget)\b[\s:,]*`)
var linking = regexp.MustCompile(`(?i)^(?:to|that|about|of)\s+`)

// Remind reads "remind me at 6 to call the supplier" in any order. Without a time, at is zero. ok is false when it is no such sentence.
func Remind(q string, now time.Time) (r Reminder, ok bool, err error) {
	q = strings.Join(strings.Fields(q), " ")
	at := remindMe.FindStringIndex(q)
	if at == nil || len(q) > 400 {
		return r, false, nil
	}
	text, s := asTyped(q[at[1]:]), said{}
	typed := text
	text, span := apartBy(text)
	whole, ends := text, ""
	if cut := stopsAt.FindStringIndex(text); cut != nil && repeats.MatchString(text[:cut[0]]) {
		text, ends = text[:cut[0]], "It won't stop by itself, so tick it off when you're done"
	}
	for again := true; again; {
		again = false
		for i, k := range kinds {
			if m := heads[i].FindStringSubmatch(text); m != nil && s.take(k.name, m[1], now) {
				text, again = text[len(m[0]):], true
				break
			}
			if m := tails[i].FindStringSubmatchIndex(text); m != nil && s.take(k.name, text[m[2]:m[3]], now) {
				text, again = text[:m[0]], true
				break
			}
		}
	}
	text = strings.Trim(linking.ReplaceAllString(strings.TrimSpace(text), ""), " ,.")
	if text == "" {
		if s == (said{}) {
			return r, false, nil
		}
		text = "Reminder" // "remind me at 6" is a time with nothing to name
	}
	note, drop := unkept(text, whole, s)
	if drop { // no time at all is better than one that was guessed: the words stay whole
		text, s = strings.Trim(linking.ReplaceAllString(typed, ""), " ,."), said{}
	}
	if note == "" && s.every != "" {
		note = ends
	}
	first := []rune(text)
	first[0] = []rune(strings.ToUpper(string(first[0])))[0]
	r = Reminder{Text: string(first), Set: now, Note: note}
	r.At, err = s.at(now)
	r.Every = s.every
	if s.every != "" && !r.At.IsZero() {
		h, m := s.likely()
		r.Clock = fmt.Sprintf("%02d:%02d", h%24, m)
		if span > 0 {
			r.Every = "days " + strconv.Itoa(span)
		}
	}
	return r, true, err
}

// Thing is something that can be done for a while: a game, a mode, or a part of the person's life.
type Thing struct {
	Kind  string // game, mode, area
	ID    string
	Name  string
	Words []string
}

var forWhile = regexp.MustCompile(`(?i)^(?:please\s+)?(?:(?:let'?s|i want to|i'll)\s+)?(?:play|start|do|open)?\s*(.+?)\s+(?:for\s+(` + long + `)|(?:until|till)\s+(` + hour + `|\d{1,2}))[.!]*$`)
var other = regexp.MustCompile(`[^\pL\pN]+`)

// For reads "Siege for an hour" or "study until 7". It is only such a sentence when the thing is one of those given.
func For(q string, things []Thing, now time.Time) (what Thing, until time.Time, ok bool) {
	m := forWhile.FindStringSubmatch(strings.Join(strings.Fields(q), " "))
	if m == nil {
		return
	}
	if m[2] != "" {
		d, good := Long(m[2])
		if !good || d > 16*time.Hour {
			return
		}
		until = now.Add(d)
	} else {
		s := said{}
		if !s.setClock(strings.ToLower(m[3])) {
			return
		}
		until, _ = s.at(now)
		if until.IsZero() || until.Sub(now) > 16*time.Hour {
			return
		}
	}
	what, ok = find(m[1], things)
	return
}

func find(q string, things []Thing) (Thing, bool) {
	flat := func(s string) string { return strings.TrimSpace(other.ReplaceAllString(strings.ToLower(s), " ")) }
	q = strings.TrimSuffix(flat(q), " mode")
	short := strings.ReplaceAll(q, " ", "")
	if short == "" {
		return Thing{}, false
	}
	for _, t := range things { // its name, a word for it, or its first letters: poe 2, cs2
		letters := ""
		for _, w := range strings.Fields(flat(t.Name)) {
			if letters += w[:1]; w[0] >= '0' && w[0] <= '9' {
				letters += w[1:]
			}
		}
		if flat(t.Name) == q || len(letters) > 1 && letters == short || slices.ContainsFunc(t.Words, func(w string) bool { return flat(w) == q }) {
			return t, true
		}
	}
	at := -1
	for i, t := range things { // whole words of its name are enough when only one thing has them
		if len(q) > 2 && strings.Contains(" "+flat(t.Name)+" ", " "+q+" ") {
			if at >= 0 {
				return Thing{}, false
			}
			at = i
		}
	}
	if at < 0 {
		return Thing{}, false
	}
	return things[at], true
}
