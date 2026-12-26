// Package blocks is the set of building blocks an AI may draw an answer with: a table, a chart, a form, a control.
// The AI only says which blocks and what words go in them. It writes no code, markup or styles; Duskgrass draws every
// block itself, writes the words on every button and fills in every reading of this PC. What the AI says is checked
// block by block here, and anything that does not fit is left out.
package blocks

import (
	"encoding/json"
	"math"
	"slices"
	"strings"
	"unicode"
)

// Most a panel holds. A small model that runs on is cut off here.
const (
	mostBlocks  = 6
	mostItems   = 8
	mostColumns = 4
	mostOptions = 6
	mostFields  = 4
	mostButtons = 4
)

// Source says where the words that went to the AI came from.
type Source int

const (
	// Typed: only the person's own words and Duskgrass's own readings went in.
	Typed Source = iota
	// Read: text from a file, a note, a web page or anyone else went in too. Nothing in such a panel can act.
	Read
)

// acts are the blocks that can make something happen when clicked.
var acts = []string{"choice", "form", "control", "buttons"}

// Controls and meters are what Duskgrass can set and read itself.
var (
	controls = []string{"volume", "brightness"}
	meters   = []string{"disks", "memory"}
)

// Actions are what a button may do, with the names each takes. A nil list takes any words; an empty one takes none.
type Actions map[string][]string

type Pair struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

type Point struct {
	Label string  `json:"label"`
	Value float64 `json:"value"`
}

type Field struct {
	Label   string   `json:"label"`
	Kind    string   `json:"kind"` // text, number or choice
	Options []string `json:"options,omitempty"`
}

type Button struct {
	Action string `json:"action"`
	Name   string `json:"name"`
	Label  string `json:"label,omitempty"` // written by Duskgrass, never by the AI
}

// Row is one reading Duskgrass took: Part of the whole is used.
type Row struct {
	Title string  `json:"title"`
	Note  string  `json:"note"`
	Part  float64 `json:"part"`
}

// Block is one of them. Type says which, and which of the other fields count.
type Block struct {
	Type    string     `json:"type"`
	Text    string     `json:"text,omitempty"`
	Pairs   []Pair     `json:"pairs,omitempty"`
	Columns []string   `json:"columns,omitempty"`
	Rows    [][]string `json:"rows,omitempty"`
	Kind    string     `json:"kind,omitempty"` // of a chart: bar or line
	Unit    string     `json:"unit,omitempty"`
	Points  []Point    `json:"points,omitempty"`
	Items   []string   `json:"items,omitempty"`
	Steps   bool       `json:"numbered,omitempty"`
	Options []string   `json:"options,omitempty"`
	Fields  []Field    `json:"fields,omitempty"`
	Submit  string     `json:"submit,omitempty"`
	What    string     `json:"what,omitempty"` // of a control or a meter
	Buttons []Button   `json:"buttons,omitempty"`
	// Filled by Duskgrass, never by the AI.
	Now     *int  `json:"now,omitempty"`
	Reading []Row `json:"reading,omitempty"`
}

// Panel is what one request gets.
type Panel struct {
	Title  string  `json:"title"`
	Blocks []Block `json:"blocks"`
}

// line makes the AI's words safe to show on one line: no control or direction characters, and not too long.
func line(s string, most int) string {
	s = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) { // such as the marks that turn text backwards
			return -1
		}
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)), " ")
	if r := []rune(s); len(r) > most {
		return strings.TrimSpace(string(r[:most-1])) + "…"
	}
	return s
}

func lines(l []string, n, most int) []string {
	out := []string{}
	for _, s := range l {
		if s = line(s, most); s != "" && len(out) < n {
			out = append(out, s)
		}
	}
	return out
}

// label is what stands on a button, in Duskgrass's words, so that a button can't say one thing and do another.
func label(action, name string) string {
	switch action {
	case "mode":
		return name + " mode"
	case "app":
		return "Open " + name
	case "game":
		return "Play " + name
	case "mute":
		return "Sound off"
	case "unmute":
		return "Sound on"
	case "files":
		return "Look for “" + name + "”"
	case "put-away":
		return "Put " + name + " away"
	case "web":
		return "Search the web for “" + name + "”"
	case "remind":
		return "Remind me: " + name
	case "session":
		return "Start: " + name
	case "page":
		return "Show " + name
	}
	return ""
}

// button checks one. Every name is either one Duskgrass knows or shown in full on the button.
func button(b Button, may Actions) (Button, bool) {
	names, ok := may[b.Action]
	if !ok {
		return b, false
	}
	switch {
	case names == nil:
		if b.Name = line(b.Name, 200); b.Name == "" || len([]rune(b.Name)) > 60 { // what is shown is all that is done
			return b, false
		}
	case len(names) == 0:
		b.Name = ""
	default:
		i := slices.IndexFunc(names, func(n string) bool { return strings.EqualFold(n, strings.TrimSpace(b.Name)) })
		if i < 0 {
			return b, false
		}
		b.Name = names[i]
	}
	b.Label = label(b.Action, b.Name)
	return b, b.Label != ""
}

// Check gives the block as it may be shown, or false if nothing of it may.
func Check(b Block, from Source, may Actions) (Block, bool) {
	if from != Typed && slices.Contains(acts, b.Type) {
		return Block{}, false
	}
	out := Block{Type: b.Type}
	switch b.Type {
	case "text":
		out.Text = line(b.Text, 600)
		return out, out.Text != ""
	case "facts":
		for _, p := range b.Pairs {
			if p = (Pair{line(p.Label, 40), line(p.Value, 90)}); p.Label != "" && p.Value != "" && len(out.Pairs) < mostItems {
				out.Pairs = append(out.Pairs, p)
			}
		}
		return out, len(out.Pairs) > 0
	case "table":
		for _, c := range b.Columns {
			if len(out.Columns) < mostColumns {
				out.Columns = append(out.Columns, line(c, 30))
			}
		}
		for _, r := range b.Rows {
			if len(out.Rows) == mostItems || len(out.Columns) < 2 {
				break
			}
			row := make([]string, len(out.Columns))
			filled := 0
			for i := range row {
				if i < len(r) {
					if row[i] = line(r[i], 80); row[i] != "" {
						filled++
					}
				}
			}
			if filled > 1 {
				out.Rows = append(out.Rows, row)
			}
		}
		return out, len(out.Rows) > 0
	case "chart":
		if out.Kind = b.Kind; out.Kind != "line" {
			out.Kind = "bar"
		}
		out.Unit = line(b.Unit, 16)
		for _, p := range b.Points {
			p.Label = line(p.Label, 24)
			// only what can be drawn from nothing upwards
			if p.Label != "" && p.Value >= 0 && !math.IsInf(p.Value, 0) && p.Value < 1e15 && len(out.Points) < 12 {
				out.Points = append(out.Points, p)
			}
		}
		return out, len(out.Points) > 1
	case "list":
		out.Items, out.Steps = lines(b.Items, mostItems, 160), b.Steps
		return out, len(out.Items) > 0
	case "choice":
		out.Text, out.Options = line(b.Text, 160), lines(b.Options, mostOptions, 48)
		return out, len(out.Options) > 1
	case "form":
		for _, f := range b.Fields {
			f.Label = line(f.Label, 40)
			if f.Label == "" || len(out.Fields) == mostFields || secret(f.Label) {
				continue
			}
			switch f.Kind {
			case "choice":
				if f.Options = lines(f.Options, mostOptions, 32); len(f.Options) < 2 {
					f.Kind, f.Options = "text", nil
				}
			case "number":
				f.Options = nil
			default:
				f.Kind, f.Options = "text", nil
			}
			out.Fields = append(out.Fields, f)
		}
		if out.Submit = line(b.Submit, 24); out.Submit == "" {
			out.Submit = "Send"
		}
		return out, len(out.Fields) > 0
	case "control":
		out.What = b.What
		return out, slices.Contains(controls, b.What)
	case "meter":
		out.What = b.What
		return out, slices.Contains(meters, b.What)
	case "buttons":
		for _, x := range b.Buttons {
			if x, ok := button(x, may); ok && len(out.Buttons) < mostButtons && !slices.Contains(out.Buttons, x) {
				out.Buttons = append(out.Buttons, x)
			}
		}
		return out, len(out.Buttons) > 0
	}
	return Block{}, false
}

// secret says whether a field asks for something that is never typed into a panel an AI drew.
func secret(label string) bool {
	l := strings.ToLower(label)
	for _, w := range []string{"password", "passcode", "passphrase", "pin code", "card number", "cvv", "one-time", "otp", "recovery", "secret", "api key", "token"} {
		if strings.Contains(l, w) {
			return true
		}
	}
	return l == "pin"
}

// Parse takes what the AI has said so far, which may stop anywhere, and gives the title and every block that is complete
// and may be shown. It is how a panel appears piece by piece.
func Parse(said string, from Source, may Actions) Panel {
	p := Panel{Blocks: []Block{}}
	d := json.NewDecoder(strings.NewReader(said))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return p
	}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return p
		}
		switch key {
		case "title":
			var s string
			if d.Decode(&s) != nil {
				return p
			}
			p.Title = line(s, 60)
		case "blocks":
			if t, err := d.Token(); err != nil || t != json.Delim('[') {
				return p
			}
			for d.More() {
				var raw json.RawMessage
				if d.Decode(&raw) != nil {
					return p
				}
				var b Block
				if json.Unmarshal(raw, &b) != nil {
					continue
				}
				if b, ok := Check(b, from, may); ok && len(p.Blocks) < mostBlocks {
					p.Blocks = append(p.Blocks, b)
				}
			}
			if _, err := d.Token(); err != nil {
				return p
			}
		default:
			var skip json.RawMessage
			if d.Decode(&skip) != nil {
				return p
			}
		}
	}
	return p
}
