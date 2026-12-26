package moving

import (
	"archive/zip"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"field/carry"
	"field/flow"
)

const about = `What Duskgrass kept, in files other programs open.

favourites.html   your browser favourites; every browser imports it
history.csv       the pages you visited, for any spreadsheet
reminders.ics     your reminders, for any calendar
reminders.csv     the same, with what is done
year.csv          what you finished, day by day
everything/       every file Duskgrass remembers, as it keeps it (JSON and text)

This zip is not locked. Anyone who has it can read it.
Saved browser passwords are not in it: export those from the browser itself.
`

// cell keeps a spreadsheet from running a title as a formula.
func cell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func load(dir, name string, to any) bool {
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	return err == nil && json.Unmarshal(b, to) == nil
}

func table(w io.Writer, rows [][]string) error {
	c := csv.NewWriter(w)
	for _, r := range rows {
		for i := range r {
			r[i] = cell(r[i])
		}
		if err := c.Write(r); err != nil {
			return err
		}
	}
	c.Flush()
	return c.Error()
}

type visit struct {
	URL, Title string
	At         int64
	Times      int
}

func favourites(w io.Writer, l []visit) error {
	var b strings.Builder
	b.WriteString("<!DOCTYPE NETSCAPE-Bookmark-file-1>\n<META HTTP-EQUIV=\"Content-Type\" CONTENT=\"text/html; charset=UTF-8\">\n<TITLE>Bookmarks</TITLE>\n<H1>Bookmarks</H1>\n<DL><p>\n")
	for _, v := range l {
		fmt.Fprintf(&b, "    <DT><A HREF=\"%s\">%s</A>\n", html.EscapeString(v.URL), html.EscapeString(v.Title))
	}
	b.WriteString("</DL><p>\n")
	_, err := io.WriteString(w, b.String())
	return err
}

// text escapes and folds one line as calendars want it.
func line(b *strings.Builder, name, value string) {
	value = strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r", "", "\n", `\n`).Replace(value)
	s, n := name+":"+value, 0
	for _, r := range s {
		size := len(string(r))
		if n+size > 73 {
			b.WriteString("\r\n ")
			n = 1
		}
		b.WriteRune(r)
		n += size
	}
	b.WriteString("\r\n")
}

func rule(every string) string {
	days := map[string]string{"monday": "MO", "tuesday": "TU", "wednesday": "WE", "thursday": "TH", "friday": "FR", "saturday": "SA", "sunday": "SU"}
	switch every {
	case "day", "morning", "evening":
		return "FREQ=DAILY"
	case "weekday":
		return "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR"
	}
	if d := days[every]; d != "" {
		return "FREQ=WEEKLY;BYDAY=" + d
	}
	return ""
}

// calendar holds the reminders that have a time and are still to come. Times are the clock's, wherever it is read, as
// a reminder for 9 stays one for 9.
func calendar(w io.Writer, l []flow.Reminder, now time.Time) error {
	var b strings.Builder
	b.WriteString("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Duskgrass//EN\r\n")
	for _, r := range l {
		if r.At.IsZero() || !r.Done.IsZero() && r.Every == "" {
			continue
		}
		b.WriteString("BEGIN:VEVENT\r\n")
		line(&b, "UID", r.ID+"@duskgrass")
		b.WriteString("DTSTAMP:" + now.UTC().Format("20060102T150405Z") + "\r\n")
		at := r.At.In(now.Location())
		b.WriteString("DTSTART:" + at.Format("20060102T150405") + "\r\n")
		if rr := rule(r.Every); rr != "" {
			b.WriteString("RRULE:" + rr + "\r\n")
		}
		line(&b, "SUMMARY", r.Text)
		b.WriteString("BEGIN:VALARM\r\nACTION:DISPLAY\r\nTRIGGER:PT0M\r\n")
		line(&b, "DESCRIPTION", r.Text)
		b.WriteString("END:VALARM\r\nEND:VEVENT\r\n")
	}
	b.WriteString("END:VCALENDAR\r\n")
	_, err := io.WriteString(w, b.String())
	return err
}

// Export writes dir's memory into one ordinary zip, which must not be there yet. It says how many files are in it.
func Export(dir, file string, now time.Time) (n int, err error) {
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return 0, fmt.Errorf("That folder can't be made: %w", err)
	}
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return 0, fmt.Errorf("The export can't be written there: %w", err)
	}
	defer func() {
		f.Close()
		if err != nil {
			os.Remove(file)
		}
	}()
	z := zip.NewWriter(f)
	entry := func(name string, fill func(io.Writer) error) error {
		w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: now})
		if err != nil {
			return err
		}
		n++
		return fill(w)
	}
	text := func(s string) func(io.Writer) error {
		return func(w io.Writer) error { _, err := io.WriteString(w, s); return err }
	}
	if err := entry("read me.txt", text(about)); err != nil {
		return 0, err
	}
	var fav, past []visit
	if load(dir, "browser-favourites.json", &fav) {
		if err := entry("favourites.html", func(w io.Writer) error { return favourites(w, fav) }); err != nil {
			return 0, err
		}
	}
	if load(dir, "browser-history.json", &past) {
		rows := [][]string{{"last visit", "times", "title", "address"}}
		for _, v := range past {
			rows = append(rows, []string{stamp(v.At, now), strconv.Itoa(v.Times), v.Title, v.URL})
		}
		if err := entry("history.csv", func(w io.Writer) error { return table(w, rows) }); err != nil {
			return 0, err
		}
	}
	var waiting struct{ Reminders []flow.Reminder }
	if load(dir, "me/flow.json", &waiting) {
		rows := [][]string{{"reminder", "when", "every", "done"}}
		day := func(t time.Time) string {
			if t.IsZero() {
				return ""
			}
			return t.In(now.Location()).Format("2006-01-02 15:04")
		}
		for _, r := range waiting.Reminders {
			rows = append(rows, []string{r.Text, day(r.At), r.Every, day(r.Done)})
		}
		if err := errors.Join(entry("reminders.csv", func(w io.Writer) error { return table(w, rows) }),
			entry("reminders.ics", func(w io.Writer) error { return calendar(w, waiting.Reminders, now) })); err != nil {
			return 0, err
		}
	}
	var year struct {
		Days map[string]struct {
			Here int
			Did  []struct{ Text string }
		}
	}
	if load(dir, "year.json", &year) {
		rows := [][]string{{"day", "minutes here", "finished"}}
		var days []string
		for d := range year.Days {
			days = append(days, d)
		}
		slices.Sort(days)
		for _, d := range days {
			var did []string
			for _, x := range year.Days[d].Did {
				did = append(did, x.Text)
			}
			rows = append(rows, []string{d, strconv.Itoa(year.Days[d].Here / 60), strings.Join(did, "; ")})
		}
		if err := entry("year.csv", func(w io.Writer) error { return table(w, rows) }); err != nil {
			return 0, err
		}
	}
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if top, _, _ := strings.Cut(rel, "/"); rel != "." && top != "me" && top != "claude" {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || carry.Class(rel) == carry.Not {
			return nil
		}
		in, err := os.Open(p)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		defer in.Close()
		return entry("everything/"+rel, func(w io.Writer) error { _, err := io.Copy(w, in); return err })
	})
	if err != nil {
		return 0, err
	}
	if err := errors.Join(z.Close(), f.Sync(), f.Close()); err != nil {
		return 0, fmt.Errorf("The export was not written whole: %w", err)
	}
	return n, nil
}

func stamp(at int64, now time.Time) string {
	if at <= 0 {
		return ""
	}
	if at > 1e12 {
		at /= 1000
	}
	return time.Unix(at, 0).In(now.Location()).Format("2006-01-02 15:04")
}
