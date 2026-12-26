// Package shop reads what Windows' package manager (winget) prints, and decides what may be removed.
// winget has no output made for programs, so its tables are read by the place of their columns, in any language.
package shop

import (
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/width"
)

// Row is one program in winget's tables.
type Row struct {
	Name    string `json:"name"`
	ID      string `json:"id"`
	Version string `json:"version"`
	More    string `json:"more,omitempty"` // the newer version in a list of updates, or why it was found
	Cut     bool   `json:"-"`              // the number was too long for the table, so it is only its start
}

var escape = regexp.MustCompile("\x1b\\[[0-9;?]*[A-Za-z]")

func lines(out string) (l []string) {
	for _, s := range strings.Split(out, "\n") {
		s = strings.TrimRight(escape.ReplaceAllString(s, ""), "\r ")
		if i := strings.LastIndexByte(s, '\r'); i >= 0 { // what was drawn over: a turning wheel, a bar
			s = s[i+1:]
		}
		l = append(l, s)
	}
	return l
}

func cells(r rune) int {
	if unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf) {
		return 0
	}
	if k := width.LookupRune(r).Kind(); k == width.EastAsianWide || k == width.EastAsianFullwidth {
		return 2
	}
	return 1
}

// cut splits a line where the columns of its table begin.
func cut(s string, at []int) []string {
	out, col, n := make([]string, len(at)), 0, 0
	var b strings.Builder
	for _, r := range s {
		if n+1 < len(at) && col >= at[n+1] {
			out[n] = strings.TrimSpace(b.String())
			b.Reset()
			n++
		}
		b.WriteRune(r)
		col += cells(r)
	}
	out[n] = strings.TrimSpace(b.String())
	return out
}

var rule = regexp.MustCompile(`^-{8,}$`)

// Table reads the first table: name, number, version and one more column.
func Table(out string) []Row {
	l, rows := lines(out), []Row{}
	i := slices.IndexFunc(l, rule.MatchString)
	if i < 1 {
		return rows
	}
	var at []int
	col, gap := 0, true
	for _, r := range l[i-1] {
		if r != ' ' && gap {
			at = append(at, col)
		}
		gap = r == ' '
		col += cells(r)
	}
	if len(at) < 3 {
		return rows
	}
	for _, s := range l[i+1:] {
		c := cut(s, at)
		if s == "" || c[0] == "" || c[1] == "" || c[2] == "" || strings.ContainsRune(c[1], ' ') { // the words under the table
			break
		}
		r := Row{Name: c[0], ID: c[1], Version: c[2]}
		if len(c) > 3 {
			r.More = c[3]
		}
		if s, ok := strings.CutSuffix(r.ID, "…"); ok {
			r.ID, r.Cut = s, true
		}
		if r.Cut || GoodID(r.ID) {
			rows = append(rows, r)
		}
	}
	return rows
}

// The length is checked apart: a count in the pattern over every letter and number there is cost 5 MB at each start.
var id = regexp.MustCompile(`^[\pL\pN][\pL\pN._+-]+$`)

// GoodID is true for what can be the number of a package, and so can't be mistaken for an option.
func GoodID(s string) bool { return utf8.RuneCountInString(s) <= 128 && id.MatchString(s) }

// About is what the question says about a program before it is installed.
type About struct {
	Name, Version, Publisher, License string
	URL                               string // where its installer comes from
}

// Show reads winget's page about one program. What it can't find stays empty.
func Show(out, id string) (a About) {
	for _, s := range lines(out) {
		if n, ok := strings.CutSuffix(s, " ["+id+"]"); ok && a.Name == "" {
			_, a.Name, _ = strings.Cut(n, " ") // "Found" comes first
			continue
		}
		label, v, ok := strings.Cut(strings.TrimSpace(s), ": ")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		first := func(to *string) {
			if *to == "" {
				*to = v
			}
		}
		indent := strings.HasPrefix(s, " ")
		switch {
		case label == "Version" && !indent:
			first(&a.Version)
		case label == "Publisher" && !indent:
			first(&a.Publisher)
		case label == "License" && !indent:
			first(&a.License)
		case indent && a.URL == "":
			if u, err := url.Parse(v); err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && (label == "Installer Url" || installer(u.Path)) {
				a.URL = v
			}
		}
	}
	return a
}

func installer(p string) bool {
	return slices.Contains([]string{".exe", ".msi", ".msix", ".msixbundle", ".appx", ".zip"}, strings.ToLower(path.Ext(p)))
}

// Split takes a program's own remove command apart: the file, and everything after it.
func Split(command string) (exe, args string) {
	c := strings.TrimSpace(command)
	if strings.HasPrefix(c, `"`) {
		exe, args, _ = strings.Cut(c[1:], `"`)
		return exe, strings.TrimSpace(args)
	}
	low := strings.ToLower(c)
	for from := 0; ; {
		i := strings.Index(low[from:], ".exe")
		if i < 0 {
			return "", ""
		}
		from += i + 4
		if from == len(c) || c[from] == ' ' {
			return c[:from], strings.TrimSpace(c[from:])
		}
	}
}

var msi = regexp.MustCompile(`(?i)^\{[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}\}$`)

// IsMSI is true for the number of a program that Windows Installer put there.
func IsMSI(key string) bool { return msi.MatchString(key) }

// Keep says why a program should not be removed from here, or nothing.
func Keep(name, publisher string) string {
	n, p := strings.ToLower(name), strings.ToLower(publisher)
	has := func(words ...string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(n, w) })
	}
	switch {
	case has("webview2"):
		return "Duskgrass and other programs are drawn with it"
	case has("visual c++", "windows desktop runtime", "microsoft .net", "asp.net", "vulkan run", "directx", "windows app runtime", "app installer", "microsoft update health"):
		return "Other programs need it to run"
	case has("battleye", "easyanticheat", "easy anti-cheat", "riot vanguard"):
		return "It guards a game against cheating"
	case has("driver", "chipset", "firmware", "physx"), strings.Contains(p, "nvidia"), strings.Contains(p, "realtek"), strings.Contains(p, "advanced micro devices"), strings.HasPrefix(p, "intel"):
		return "Part of this PC's hardware runs with it"
	}
	return ""
}

// StoreKeep is Keep for a Store app, by its family. What comes with Windows stays.
func StoreKeep(family string) string {
	f := strings.ToLower(family)
	if _, maker, ok := strings.Cut(f, "_"); !ok || maker == "8wekyb3d8bbwe" || maker == "cw5n1h2txyewy" { // Microsoft, and Windows itself
		return "It comes with Windows"
	}
	return Keep(family, family)
}

// Family checks the name of a Store app's family before it goes anywhere.
var Family = regexp.MustCompile(`^[A-Za-z0-9.-]{3,50}_[a-z0-9]{13}$`)

// Why turns the number winget or an installer ends with into words. Nothing means that it worked.
func Why(code uint32) (note, wrong string) {
	switch code {
	case 0:
		return "", ""
	case 3010, 1641, 0x8A150109, 0x8A15010B:
		return "It is finished after a restart", ""
	case 1602, 1223, 0x8A15010C, 0x800704C7:
		return "", "It was cancelled"
	case 1618, 0x8A150102:
		return "", "Another installation is running. Try again when it is done"
	case 0x8A150011:
		return "", "The download is not what it should be, so nothing was installed"
	case 0x8A150010:
		return "", "It has no version for this PC"
	case 0x8A150014:
		return "", "It was not found any more"
	case 0x8A150107:
		return "", "It needs the internet, and the PC is offline"
	case 0x8A150019:
		return "", "Windows did not get your permission"
	case 0x8A150008:
		return "", "The download did not work"
	case 0x8A15002B:
		return "It is up to date already", ""
	case 0x8A150061, 0x8A15010D:
		return "It is installed already", ""
	case 0x8A150101, 0x8A150103, 0x8A150111:
		return "", "It is open. Close it and try again"
	case 0x8A150105:
		return "", "There is not enough room on the drive"
	}
	return "", "It did not work"
}

// Versions reads the list winget prints for "show --versions": the lines under the rule.
func Versions(out string) (v []string) {
	l := lines(out)
	i := slices.IndexFunc(l, func(s string) bool { return s != "" && strings.Trim(s, "-") == "" }) // as wide as the longest version
	for _, s := range l[i+1:] {
		if s = strings.TrimSpace(s); i >= 0 && s != "" {
			v = append(v, s)
		}
	}
	return v
}
