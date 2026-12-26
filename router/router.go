// Package router sends each request to the cheapest thing that can do it: a fixed rule that needs no AI, and only then
// the AI chosen for the box. It also counts what each AI used and what was thrown away.
//
// The rules only ever open, switch, set sound and screen or lock the PC (Plain), and only what the request itself names. Everything
// else goes on to the AI, and whatever asks first still asks.
package router

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Names are what can be opened here.
type Names struct{ Modes, Apps, Games []string }

var plain = []string{"mode", "app", "game", "volume", "screen", "mute", "unmute", "lock"}

// Plain says whether a rule may do this action.
func Plain(action string) bool { return slices.Contains(plain, action) }

var (
	before = regexp.MustCompile(`^(?:(?:hey|ok|okay|please|can you|could you|would you|will you)[ ,]+)+`)
	after  = regexp.MustCompile(`(?:[ ,]+(?:please|for me|now|thanks|thank you))+$`)
	opener = regexp.MustCompile(`\b(?:open|start|launch|run|play|fire up|bring up|switch to|go to|put on|load)\b`)
	// words that turn a request around, put it off or make it about something else than opening or setting
	not    = regexp.MustCompile(`\b(?:not|don't|dont|do not|never|no|stop|cancel|close|quit|kill|end|exit|uninstall|install|remove|delete|update|unless|if|later|tomorrow|tonight|after|before|until|in \d+|at \d+:\d+|remind|how|what|why|when|where|who|which|is|are|was|does|did)\b`)
	digits = regexp.MustCompile(`\d+`)
	lock   = regexp.MustCompile(`^lock(?: (?:the|my|this))?(?: (?:pc|computer|screen|laptop))?$`)
)

func clean(said string) string {
	s := strings.Join(strings.Fields(strings.ToLower(strings.ReplaceAll(said, "’", "'"))), " ")
	s = strings.TrimRight(s, " .!?")
	return after.ReplaceAllString(before.ReplaceAllString(s, ""), "")
}

// short says whether the request is one short thing, which is all a rule takes on.
func short(s string) bool {
	return s != "" && len(strings.Fields(s)) <= 12 && !not.MatchString(s) && !strings.ContainsAny(s, ",;:") &&
		!strings.Contains(s, " and ") && !strings.Contains(s, " then ")
}

func word(s, w string) bool {
	ok, _ := regexp.MatchString(`(?:^|[^\pL\pN])`+regexp.QuoteMeta(w)+`(?:$|[^\pL\pN])`, s)
	return ok
}

// filler are the words that can stand beside what is asked for without changing it. With any other word left over, such
// as a playlist "on Spotify", there is more to the request than a rule can do.
var filler = strings.Fields("i i'd i'm want wanna to let let's lets me us my the a an some up please it now time feel like " +
	"can you get running open start launch run play fire bring switch go put on load mode app game volume sound level " +
	"brightness screen set turn make at be should down percent music mute unmute silence off")

// only says whether nothing but the name and filler words are in the request.
func only(s, name string) bool {
	if name != "" {
		s = regexp.MustCompile(`(^|[^\pL\pN])`+regexp.QuoteMeta(name)+`($|[^\pL\pN])`).ReplaceAllString(s, "$1 $2")
	}
	for _, w := range strings.Fields(strings.ReplaceAll(s, "%", " ")) {
		if !slices.Contains(filler, w) {
			return false
		}
	}
	return true
}

// Fixed is the step with no AI. The request has to be one short thing that says what to do and names exactly one thing to
// do it to, with nothing else in it. ok is false whenever that is in any doubt, and the AI gets the request.
func Fixed(said string, n Names) (action, name string, ok bool) {
	s := clean(said)
	if !short(s) {
		return "", "", false
	}
	if only(s, "") {
		switch {
		case word(s, "unmute") && !word(s, "mute") || strings.HasSuffix(s, "sound on"):
			return "unmute", "", true
		case word(s, "mute") && !word(s, "unmute") || word(s, "silence") || strings.HasSuffix(s, "sound off"):
			return "mute", "", true
		}
	}
	if lock.MatchString(s) {
		return "lock", "", true
	}
	if s == "brighter" || s == "dimmer" {
		return "screen", s, true
	}
	if l := digits.FindAllString(s, -1); len(l) == 1 && only(s, l[0]) && !opener.MatchString(strings.ReplaceAll(s, "put on", "")) {
		v, _ := strconv.Atoi(l[0])
		sound, screen := word(s, "volume") || word(s, "sound"), word(s, "screen") || word(s, "brightness")
		// "down 30" is a step from where it is, "down to 30" is where it goes
		step := (word(s, "up") || word(s, "down")) && !word(strings.ReplaceAll(s, "%", " "), "to "+l[0])
		if v <= 100 && sound != screen && !step {
			if screen {
				return "screen", strconv.Itoa(v), true
			}
			return "volume", strconv.Itoa(v), true
		}
	}
	if !opener.MatchString(s) && !strings.HasSuffix(s, " mode") {
		return "", "", false
	}
	found := 0
	for _, k := range []struct {
		action string
		list   []string
	}{{"mode", n.Modes}, {"app", n.Apps}, {"game", n.Games}} {
		var seen []string
		for _, x := range k.list {
			l := strings.ToLower(x)
			if slices.Contains(seen, l) || !word(s, l) || !only(s, l) || !opener.MatchString(s) && s != l+" mode" && k.action != "mode" {
				continue
			}
			seen = append(seen, l)
			action, name, found = k.action, x, found+1
		}
	}
	if found != 1 {
		return "", "", false
	}
	return action, name, true
}
