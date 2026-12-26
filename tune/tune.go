// Package tune is the everyday part of Windows' own Settings that Duskgrass takes over: how the mouse and the keys
// behave, how windows look, what games get, and the adverts. It is a list. Each setting is made of a few numbers that
// Windows keeps, and this package says what those numbers mean and what they become. Reading and writing them is the
// caller's. All of it belongs to the person who is signed in, so none of it needs an administrator.
package tune

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Missing is a number that Windows does not have, which for some settings means "as delivered".
const Missing = -1

// Choice is one answer the page offers.
type Choice struct {
	Value int    `json:"value"`
	Name  string `json:"name"`
}

// Reg is one number in the person's own part of the registry.
type Reg struct{ Path, Name string }

// Setting is one of them.
type Setting struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Note    string   `json:"note"`
	Group   string   `json:"group"`
	Choices []Choice `json:"choices"` // none: a switch
	least   int
	most    int
	Regs    []Reg                        `json:"-"` // where it is kept; empty when Windows is asked for it by ID
	value   func(raw []int) int          // what the numbers mean
	raw     func(v int, was []int) []int // what they become
}

const (
	cv  = `Software\Microsoft\Windows\CurrentVersion\`
	cdm = cv + `ContentDeliveryManager`
)

// first is a setting that is one number, kept as it is meant.
func first(raw []int) int       { return raw[0] }
func same(v int, _ []int) []int { return []int{v} }

// every sets all its numbers alike. on is what they are when the setting is on, missing what no number means.
func every(on, off, missing int) (func([]int) int, func(int, []int) []int) {
	value := func(raw []int) int {
		for _, n := range raw {
			if n == Missing {
				n = missing
			}
			if n == on {
				return 1
			}
		}
		return 0
	}
	return value, func(v int, was []int) []int {
		to := off
		if v == 1 {
			to = on
		}
		return slices.Repeat([]int{to}, len(was))
	}
}

// All is the list, in the order of the page.
var All = func() []Setting {
	reg := func(id, group, title, note string, on, off, missing int, regs ...Reg) Setting {
		s := Setting{ID: id, Title: title, Note: note, Group: group, most: 1, Regs: regs}
		s.value, s.raw = every(on, off, missing)
		return s
	}
	number := func(id, group, title, note string, least, most int, c ...Choice) Setting {
		return Setting{ID: id, Title: title, Note: note, Group: group, Choices: c, least: least, most: most, value: first, raw: same}
	}
	return []Setting{
		number("mouse-speed", "Mouse", "Pointer speed", "10 is how Windows comes", 1, 20, Choice{4, "Slow"}, Choice{7, "Calm"}, Choice{10, "Usual"}, Choice{13, "Quick"}, Choice{16, "Fast"}),
		{ID: "mouse-acceleration", Group: "Mouse", Title: "Pointer speeds up", Note: "It goes further when the hand moves fast. Off gives the same distance every time", most: 1,
			value: func(raw []int) int { return min(1, raw[2]) },
			raw: func(v int, _ []int) []int {
				if v == 0 {
					return []int{0, 0, 0}
				}
				return []int{6, 10, 1}
			}},
		number("mouse-lines", "Mouse", "The wheel moves", "Lines at each step", 1, 20, Choice{1, "1"}, Choice{3, "3"}, Choice{5, "5"}, Choice{8, "8"}, Choice{12, "12"}),
		number("mouse-double", "Mouse", "Double click", "How far apart the two clicks may be", 200, 900, Choice{300, "Quick"}, Choice{500, "Usual"}, Choice{800, "Slow"}),
		number("mouse-left", "Mouse", "Left-handed mouse", "The right button is the main one", 0, 1),

		number("key-delay", "Keyboard", "A held key repeats after", "", 0, 3, Choice{0, "¼ second"}, Choice{1, "½"}, Choice{2, "¾"}, Choice{3, "1 second"}),
		number("key-rate", "Keyboard", "And then repeats", "", 0, 31, Choice{0, "Slowly"}, Choice{15, "Steadily"}, Choice{31, "Fast"}),
		{ID: "key-interrupt", Group: "Keyboard", Title: "Holding or tapping Shift asks about Sticky Keys", Note: "Off, pressing Shift five times or holding it does nothing, as is best in games", most: 1,
			value: func(raw []int) int { // the three of them, each with its shortcut in the third bit
				for _, n := range raw {
					if n&4 != 0 {
						return 1
					}
				}
				return 0
			},
			raw: func(v int, was []int) []int {
				l := slices.Clone(was)
				for i := range l {
					l[i] = l[i]&^4 | v*4
				}
				return l
			}},

		{ID: "print-screen", Group: "Keyboard", Title: "Print Screen", Note: "With Duskgrass you draw around a part of the screen, and it is copied and kept in Pictures", most: 2,
			Choices: []Choice{{0, "Snipping Tool"}, {1, "Copies it all"}, {2, "Duskgrass"}}, // Windows' own switch, and whether Duskgrass has the key
			value: func(raw []int) int {
				if raw[1] == 1 {
					return 2
				}
				if raw[0] == 0 {
					return 1
				}
				return 0
			},
			raw: func(v int, _ []int) []int { return [][]int{{1, 0}, {0, 0}, {0, 1}}[v] }},

		reg("dark", "Windows and programs", "Dark programs", "Windows and programs that follow it are dark", 0, 1, 1,
			Reg{cv + `Themes\Personalize`, "AppsUseLightTheme"}, Reg{cv + `Themes\Personalize`, "SystemUsesLightTheme"}),
		reg("see-through", "Windows and programs", "See-through windows", "Off is a little lighter for the graphics card", 1, 0, 1, Reg{cv + `Themes\Personalize`, "EnableTransparency"}),
		number("animations", "Windows and programs", "Windows glide open and shut", "Off, they are there at once", 0, 1),
		reg("adverts", "Windows and programs", "Windows' tips and adverts", "Suggested programs, tips and the number that lets programs show you adverts of your own", 1, 0, 1,
			Reg{cv + `AdvertisingInfo`, "Enabled"}, Reg{cdm, "SilentInstalledAppsEnabled"}, Reg{cdm, "SystemPaneSuggestionsEnabled"}, Reg{cdm, "SoftLandingEnabled"},
			Reg{cdm, "SubscribedContent-338389Enabled"}, Reg{cdm, "SubscribedContent-338393Enabled"}, Reg{cdm, "SubscribedContent-353694Enabled"}, Reg{cdm, "SubscribedContent-353696Enabled"}),

		reg("game-mode", "Games", "Game Mode", "Windows holds back its own work while a game runs", 1, 0, 1, Reg{`Software\Microsoft\GameBar`, "AutoGameModeEnabled"}),
		reg("game-record", "Games", "Windows can record games", "Off frees a little of the graphics card. Your graphics card's own recorder is not touched", 1, 0, 1,
			Reg{`System\GameConfigStore`, "GameDVR_Enabled"}, Reg{cv + `GameDVR`, "AppCaptureEnabled"}),
	}
}()

// Find gives the setting with this ID, or nil.
func Find(id string) *Setting {
	if i := slices.IndexFunc(All, func(s Setting) bool { return s.ID == id }); i >= 0 {
		return &All[i]
	}
	return nil
}

// Value is what Windows' numbers mean.
func (s *Setting) Value(raw []int) int { return s.value(raw) }

// Raw is what the numbers must become for v. was is how they are now, for what is kept next to them.
func (s *Setting) Raw(v int, was []int) []int { return s.raw(v, was) }

// Words says a value as the page would.
func (s *Setting) Words(v int) string {
	for _, c := range s.Choices {
		if c.Value == v {
			return c.Name
		}
	}
	if s.least == 0 && s.most == 1 {
		return [2]string{"Off", "On"}[v&1]
	}
	return strconv.Itoa(v)
}

// Read takes "mouse-speed 12", "mouse-speed fast", "dark on" or "mouse-speed faster", as the page and an AI say it.
func Read(text string, now func(*Setting) (int, bool)) (*Setting, int, error) {
	id, to, _ := strings.Cut(strings.ToLower(strings.TrimSpace(text)), " ")
	s := Find(id)
	if s == nil {
		return nil, 0, errors.New("There is no such setting")
	}
	to = strings.TrimSpace(to)
	for _, c := range s.Choices {
		if strings.EqualFold(c.Name, to) {
			return s, c.Value, nil
		}
	}
	switched := s.least == 0 && s.most == 1
	switch {
	case switched && (to == "on" || to == "off"):
		return s, map[string]int{"on": 1, "off": 0}[to], nil
	case !switched && (to == "more" || to == "less"): // the next of the choices
		v, ok := now(s)
		if !ok {
			return nil, 0, errors.New("Windows does not say how that is now")
		}
		best, found := v, false
		for _, c := range s.Choices {
			if to == "more" && c.Value > v && (!found || c.Value < best) || to == "less" && c.Value < v && (!found || c.Value > best) {
				best, found = c.Value, true
			}
		}
		if !found {
			return nil, 0, errors.New("It goes no further")
		}
		return s, best, nil
	}
	n, err := strconv.Atoi(to)
	if err != nil || n < s.least || n > s.most {
		if switched {
			return nil, 0, errors.New("That is on or off")
		}
		return nil, 0, fmt.Errorf("That is a number from %d to %d", s.least, s.most)
	}
	return s, n, nil
}

// Names is the list for an AI: each setting and what it takes.
func Names() string {
	var l []string
	for _, s := range All {
		takes := "on or off"
		if s.most != 1 {
			takes = fmt.Sprintf("%d to %d, more or less", s.least, s.most)
		}
		l = append(l, s.ID+" ("+s.Title+": "+takes+")")
	}
	return strings.Join(l, ", ")
}

/* ---------- the way back ---------- */

// Note is how each changed setting was before Duskgrass first touched it.
type Note map[string][]int

// Keep writes down was, unless there is an older note, and forgets the note once the setting is as it says again.
func (n Note) Keep(id string, was, now []int) {
	old, ok := n[id]
	if !ok {
		old = was
		n[id] = was
	}
	if slices.Equal(old, now) {
		delete(n, id)
	}
}

/* ---------- the time zone ---------- */

// Zone is a time zone as Windows has it.
type Zone struct {
	ID   string `json:"id"`
	Name string `json:"name"` // "(UTC+05:30) Sri Jayawardenepura"
}

// Search gives the zones that say all of the words, those where a place starts with them first.
func Search(all []Zone, text string) []Zone {
	words := strings.Fields(strings.ToLower(text))
	if len(words) == 0 {
		return nil
	}
	var top, rest []Zone
	for _, z := range all {
		in := " " + strings.NewReplacer("(", " ", ")", " ", ",", " ").Replace(strings.ToLower(z.Name+" "+z.ID))
		score := 2
		for _, w := range words {
			if !strings.Contains(in, w) {
				score = 0
				break
			}
			if !strings.Contains(in, " "+w) {
				score = 1
			}
		}
		switch score {
		case 2:
			top = append(top, z)
		case 1:
			rest = append(rest, z)
		}
	}
	return append(top, rest...)
}
