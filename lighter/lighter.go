// Package lighter lists the parts of Windows whose job Duskgrass does itself, and works out how to switch one off and how to
// put it back exactly as it was. It only uses switches that Windows has for this: how a service starts, whether a scheduled
// job is on, and settings in the registry. No file of Windows is changed or removed. Its core, drivers, security and updates
// are not on the list, and what is not on the list can't be switched from here.
package lighter

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

// Kind says what a switch is.
type Kind string

const (
	Service Kind = "service" // Name is the service, the value how it starts
	Job     Kind = "job"     // Name is the scheduled job with its folder; one * may stand for the end of its name. The value is 1 for on
	Rule    Kind = "rule"    // Name is folder|value under Windows' own rules for this PC
)

// How a service starts, as Windows writes it.
const (
	Automatic = 2
	Manual    = 3
	Disabled  = 4
	Late      = 5 // automatic, a little after the others; Windows keeps that in a second place
)

// Missing stands for a value that is not there.
const Missing = -1

// Switch is one of Windows' switches.
type Switch struct {
	Kind Kind   `json:"kind"`
	Name string `json:"name"`
}

// off is the value that switches it off.
func (s Switch) off() int {
	if s.Kind == Service {
		return Disabled
	}
	return 0
}

// Part is one choice.
type Part struct {
	ID       string
	Title    string
	Instead  string   // what does the job from then on
	Lose     []string // what no longer works, and what to know before a yes
	Programs []string // whose memory it takes, by file name without .exe
	Again    bool     // it only counts from the next sign-in on
	Switches []Switch
}

// Parts are the choices, in the order they are shown.
var Parts = []Part{
	{ID: "widgets", Title: "Widgets", Instead: "Your day is on the first screen of Duskgrass",
		Lose:     []string{"The Windows panel with news and weather no longer opens"},
		Programs: []string{"widgets", "widgetservice", "widgetboard"}, Again: true,
		Switches: []Switch{{Rule, `Dsh|AllowNewsAndInterests`}}},
	{ID: "edge", Title: "Edge waiting in the background", Instead: "Duskgrass has its own browser",
		Lose:     []string{"Edge opens a little slower the first time. It still opens, and still updates", "Edge will say that it is managed, because Windows keeps this as a rule for the PC"},
		Programs: []string{"msedge"}, Again: true,
		Switches: []Switch{{Rule, `Edge|StartupBoostEnabled`}, {Rule, `Edge|BackgroundModeEnabled`}}},
	{ID: "index", Title: "Windows’ file index", Instead: "Duskgrass finds files by name and by what is in them",
		Lose:     []string{"Searching inside Outlook, File Explorer and Open and Save windows gets slower"},
		Programs: []string{"searchindexer", "searchprotocolhost", "searchfilterhost"},
		Switches: []Switch{{Service, "WSearch"}}},
	{ID: "reports", Title: "Usage reports", Instead: "Nothing needs them",
		Lose: []string{"It frees almost no memory. Less about how you use this PC is sent to Microsoft, and browsers stop checking whether they are the default"},
		Switches: []Switch{{Service, "DiagTrack"},
			{Job, `\Microsoft\Windows\Flighting\FeatureConfig\GovernedFeatureUsageProcessing`},
			{Job, `\Microsoft\Windows\Flighting\FeatureConfig\UsageDataFlushing`},
			{Job, `\Microsoft\Windows\Flighting\FeatureConfig\UsageDataReceiver`},
			{Job, `\Microsoft\Windows\Flighting\FeatureConfig\UsageDataReporting`},
			{Job, `\Microsoft\Windows\Customer Experience Improvement Program\Consolidator`},
			{Job, `\Microsoft\Windows\Customer Experience Improvement Program\UsbCeip`},
			{Job, `\Microsoft\Windows\Feedback\Siuf\DmClient`},
			{Job, `\Microsoft\Windows\Feedback\Siuf\DmClientOnScenarioDownload`},
			{Job, `\Mozilla\Firefox Default Browser Agent *`},
			{Job, `\Mozilla\Zen Default Browser Agent *`}}},
}

// Find gives a part by its name.
func Find(id string) *Part {
	i := slices.IndexFunc(Parts, func(p Part) bool { return p.ID == id })
	if i < 0 {
		return nil
	}
	return &Parts[i]
}

// Change sets one switch to a value; Missing takes the value away.
type Change struct {
	Switch
	To int `json:"to"`
}

var ErrNotOurs = errors.New("That is not one of the parts Duskgrass may switch")

// check keeps a change to the list and to values that make sense, because the program that carries it out has an
// administrator's rights and must not trust whoever started it.
func (c Change) check() error {
	if !slices.ContainsFunc(Parts, func(p Part) bool { return slices.Contains(p.Switches, c.Switch) }) {
		return ErrNotOurs
	}
	ok := false
	switch c.Kind {
	case Service:
		ok = c.To >= Automatic && c.To <= Late
	case Job:
		ok = c.To == 0 || c.To == 1
	case Rule:
		ok = c.To >= Missing && c.To <= 1
	}
	if !ok {
		return ErrNotOurs
	}
	return nil
}

// Off lists what switching the part off changes on this PC. now gives the value of each switch, and false for one this PC
// does not have. A switch that is off already is left out, so that the way back does not turn it on.
func (p *Part) Off(now func(Switch) (int, bool)) []Change {
	l := []Change{}
	for _, s := range p.Switches {
		if v, ok := now(s); ok && v != s.off() {
			l = append(l, Change{s, s.off()})
		}
	}
	return l
}

// Was is how the switches of a part were before Duskgrass changed them, and what the part cost then.
type Was struct {
	Changes []Change `json:"changes"` // the way back
	Mem     uint64   `json:"mem,omitempty"`
	At      int64    `json:"at"`
}

// Pack turns changes into one word for a command line, and Unpack back, taking only what is on the list.
func Pack(l []Change) string {
	b, _ := json.Marshal(l)
	return base64.RawURLEncoding.EncodeToString(b)
}

func Unpack(s string) ([]Change, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, ErrNotOurs
	}
	var l []Change
	if json.Unmarshal(b, &l) != nil || len(l) == 0 || len(l) > 24 { // the answer has a bit for each
		return nil, ErrNotOurs
	}
	for _, c := range l {
		if err := c.check(); err != nil {
			return nil, err
		}
	}
	return l, nil
}

/* What the program with the rights answers is one number: a bit for each change it made, and one for a failure. A change that
   was not needed, or whose job this PC does not have, is no failure and has no bit. */

const failed = 1 << 30

func Answer(made []bool, bad bool) (code uint32) {
	for i, m := range made {
		if m {
			code |= 1 << i
		}
	}
	if bad {
		code |= failed
	}
	return code
}

// Made gives the changes that the answer says were made, and whether every one that was needed worked. known is false for a
// number that is no answer, as when the program was ended: then nobody knows what was made.
func Made(l []Change, code uint32) (made []Change, ok, known bool) {
	if (code&^failed)>>len(l) != 0 {
		return nil, false, false
	}
	for i, c := range l {
		if code&(1<<i) != 0 {
			made = append(made, c)
		}
	}
	return made, code&failed == 0, true
}

// Back gives the way back for changes that were made: each switch to what it was.
func Back(made []Change, was func(Switch) int) []Change {
	l := []Change{}
	for _, c := range made {
		l = append(l, Change{c.Switch, was(c.Switch)})
	}
	return l
}

// Still keeps of a way back what is still as Duskgrass left it. A switch that somebody else has changed since stays as they
// want it. now can't tell for every switch; those count as still off.
func Still(back []Change, now func(Switch) (int, bool)) (l []Change) {
	for _, c := range back {
		if v, ok := now(c.Switch); c.Kind == Job || ok && v == c.off() {
			l = append(l, c)
		}
	}
	return l
}

// Matches says whether a job of this PC is the one a switch names.
func Matches(pattern, job string) bool {
	if head, ok := strings.CutSuffix(pattern, "*"); ok {
		return len(job) > len(head) && strings.EqualFold(job[:len(head)], head) && !strings.Contains(job[len(head):], `\`)
	}
	return strings.EqualFold(pattern, job)
}
