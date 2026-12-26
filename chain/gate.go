package chain

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

/* A small model acts on words that asked for nothing: "the song is cool" opens a program. So a change the model chose
   runs at once only when the person's own words name both the thing and the change. Otherwise it is asked about. */

// Verdict is what to do with a step the AI chose.
type Verdict int

const (
	Go  Verdict = iota // run it: the words ask for it
	Ask                // show it on a yes card first
)

// lead is the start of a request, with the polite or calling words a person may put first.
const lead = `^(?:(?:hey|ok|okay|olly|alexa|please|can you|could you|would you|will you)[ ,]+)*`

func rx(p string) *regexp.Regexp { return regexp.MustCompile(`\b(?:` + p + `)\b`) }

var (
	opens  = rx(`open|start|launch|run|play|fire up|bring up|switch|change to|go to|put on|load|show|begin|boot|enter|turn on|activate|use|let's|lets`)
	closes = rx(`close|quit|exit|kill|shut|end|stop`)
	// words that turn a request around or make it about taking something away
	not    = rx(`don't|dont|do not|never|not|no|stop|cancel|remove|delete|uninstall|close|quit|rid`)
	toMode = rx(`switch|change to|go to|turn on|activate|start|enter|put|set|mode`)
	moves  = rx(`up|down|louder|quieter|softer|lower|raise|increase|decrease|reduce|boost|crank|max|maximum|half`)
	saves  = rx(`add|set|create|put|new|make|remind`)
	diary  = rx(`calendar|schedule|appointments?|meetings?|birthday|anniversary|tasks?|(?:my|the) (?:list|tasks)`)
	more   = rx(`up|down|louder|quieter|softer|loud|lower|raise|increase|decrease|reduce|boost|crank|max|maximum|min|minimum|half|full|more|less|higher|turn|set|make|put|change`)
	number = rx(`\d+|zero|ten|twenty|thirty|forty|fifty|sixty|seventy|eighty|ninety|hundred`)
	// a few words that only go on from what was just done
	again = regexp.MustCompile(`^(?:(?:and|now|ok|okay|please|just|a|bit|little|some|even|much)\s+)*(?:more|louder|quieter|softer|less|higher|lower|brighter|dimmer|again|that one too|that too|this one too|another one(?: instead)?|the other one|same again|back|undo that)(?:\s+(?:please|now|too|instead))*$`)

	sound   = rx(`volume|sound|audio|speakers?`)
	music   = rx(`music|song|tv|headphones?`)
	alone   = rx(`louder|quieter|softer|turn (?:it )?(?:up|down)`)
	mutes   = rx(`mute|unmute|silence|shut up|sound (?:on|off)|(?:turn|switch) (?:the )?(?:sound|audio|volume) (?:on|off)|(?:turn|switch) (?:on|off) (?:the )?(?:sound|audio|volume)|be quiet|hush`)
	light   = rx(`screen|brightness|display|monitor`)
	lit     = rx(`brighter|dimmer|dim|brighten|darker`)
	mic     = rx(`mic|microphone`)
	onOff   = rx(`on|off|enable|disable|turn|switch|mute|unmute|connect|disconnect`)
	awake   = rx(`awake|sleep|sleeping|asleep|doze|dozing|screen on`)
	hold    = rx(`keep|stay|don't|dont|do not|no|on|off|until|till|for|let|stop|prevent|allow`)
	quiet   = rx(`quiet|notifications?|disturb|disturbing|dnd|silence|silent|focus|banners?|interruptions?|bother`)
	remind  = rx(`alert me|remind|reminder|reminders|remember|forget|note|to ?do|todo|alarm|wake me|get me up`)
	undoes  = rx(`disable|dismiss|deactivate|remove|delete|cancel|clear|turn off|switch off|stop`)
	timed   = rx(`for (?:\d+|an?|one|two|three|four|five|ten|half)|until|till|minutes?|hours?`)
	locks   = rx(`lock`)
	sleeps  = rx(`sleep|suspend|hibernate|nap`)
	plays   = regexp.MustCompile(lead + `(?:(?:let's|lets) )?play `)
	casts   = regexp.MustCompile(lead + `(?:start|show|skip|open|put on|listen to)\b.*\bpodcasts?\b`)
	books   = regexp.MustCompile(lead + `schedule an? .*\b(?:meeting|appointment)\b`)
	screens = rx(`games?|videos?|movies?|films?`)
	dated   = rx(`set (?:it|that|this)`)
	day     = rx(`january|february|march|april|may|june|july|august|september|october|november|december|monday|tuesday|wednesday|thursday|friday|saturday|sunday|today|tonight|tomorrow`)
	tune    = rx(`music|songs?|tracks?|tunes?|player|playing|album|playlist`)
	frees   = rx(`free|unload|clear|empty|take .* out`)
	layout  = rx(`layout|windows|arrangement`)
	places  = rx(`put|restore|use|load|switch|apply|arrange|bring|go back`)
	keeps   = rx(`remember|save|keep|store`)
	joins   = rx(`connect|reconnect|mount|bring|open`)
	// words about a room and its lamps, which are not this screen
	room = rx(`rooms?|lights|lamps?|bulbs?|kitchen|bedroom|bathroom|hallway|garage|porch`)
	// "open up" and the like say nothing about louder or higher
	phrasal = rx(`(?:open|set|wake|look|pick|bring|fire|hurry|start|boot|sign|log|back|save) up`)
	// what a file job makes or works on
	filed = rx(`files?|pdfs?|jpe?gs?|png|mp3|mp4|docx|odt|word|text|excel|csv|srt|vtt|stl|obj|3mf|subtitles|pictures?|photos?|images?|videos?|scans?|screenshots?|documents?|docs?|pages?|these|them|this|it`)
	// other ways of asking to hear something, for the music program the AI picked
	listens  = regexp.MustCompile(lead + `(?:(?:someone|(?:i (?:want|wish|would like)|i'd like)(?: you)? to) (?:re)?plays? |(?:re)?plays |replay |(?:i (?:want|wish|would like)|i'd like) to (?:hear|listen) )`)
	radioOn  = rx(`radio (?:turn )?on|turn on (?:the )?radio`)
	heard    = rx(`hear (?:about|from|back|if|whether|what|how|why)`)
	draws    = rx(`draw|paint|sketch|illustrate`)
	pictured = rx(`pictures?|images?|logos?|icons?|wallpapers?|illustrations?|posters?|drawings?|paintings?|art|artwork|banner|photos?`)
	did      = rx(`finished|done|completed|complete|i did|i've|ive|wrapped up|shipped|submitted|sent off`)
	makes    = rx(`make|draw|create|generate|paint|design|render|sketch|convert|join|merge|rotate|split|compress|shrink|resize|extract|read|add|turn|remove|take out|save`)
)

// other words people use for a kind of program
var called = map[string][]string{
	"spotify": {"music", "songs", "song", "playlist"}, "music": {"songs", "song", "playlist"},
	"chrome": {"browser", "internet"}, "edge": {"browser", "internet"}, "firefox": {"browser", "internet"}, "browser": {"internet"},
	"notepad": {"notes"}, "outlook": {"mail", "email"}, "gmail": {"mail", "email"}, "mail": {"email"},
	"explorer": {"files"}, "calculator": {"calc"},
}

// names says whether the words name the thing: a word of its name, its first letters, or another word for it.
func names(said, name string) bool {
	words := strings.FieldsFunc(strings.ToLower(said), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	flat := " " + strings.Join(words, " ") + " "
	parts := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if len(parts) == 0 {
		return false
	}
	letters := ""
	for _, p := range parts {
		if unicode.IsDigit([]rune(p)[0]) {
			letters += p
			continue
		}
		letters += string([]rune(p)[:1])
		if len([]rune(p)) >= 3 && p != "the" && p != "and" && slices.Contains(words, p) {
			return true
		}
		for _, w := range called[p] {
			if slices.Contains(words, w) {
				return true
			}
		}
	}
	return strings.Contains(flat, " "+strings.Join(parts, " ")+" ") || strings.Contains(flat, " "+strings.Join(parts, "")+" ") ||
		len(letters) > 1 && slices.Contains(words, letters)
}

var polite = regexp.MustCompile(`^(?:(?:hey|ok|okay|please|can you|could you|would you|will you|now|then)[ ,]+)+|(?:[ ,]+(?:please|for me|now|thanks|thank you|mode))+[.!?]*$`)

// Gate says for each step whether the person's words ask for it. before are the steps of the request just before, for
// words such as "a bit more" that only go on from it. Steps that change nothing, and those that ask anyway, run.
func Gate(said string, steps []Step, before ...Step) []Verdict {
	q := strings.Join(strings.Fields(strings.ToLower(strings.ReplaceAll(said, "’", "'"))), " ")
	q = strings.TrimRight(q, " .!?")
	out := make([]Verdict, len(steps))
	for i, s := range steps {
		if !asks(q, s, before) {
			out[i] = Ask
		}
	}
	return out
}

func asks(q string, s Step, before []Step) bool {
	if again.MatchString(q) && slices.ContainsFunc(before, func(b Step) bool { return b.Action == s.Action }) {
		return true
	}
	name := strings.ToLower(s.Name)
	switch s.Action {
	case "app", "game":
		// "play the beatles" asks for the music program the AI picked, though it names no program
		if s.Action == "app" && slices.Contains(called[name], "music") && (plays.MatchString(q) || casts.MatchString(q) || radioOn.MatchString(q) || listens.MatchString(q) && !heard.MatchString(q)) && !screens.MatchString(q) && !not.MatchString(q) {
			return true
		}
		return !not.MatchString(q) && names(q, name) && (opens.MatchString(q) || bare(q, name))
	case "mode":
		return !not.MatchString(q) && names(q, name) && (toMode.MatchString(q) || bare(q, name))
	case "close-program":
		return closes.MatchString(q) && names(q, name)
	case "tune": // the setting and what to set it to were both said, as in "set mouse speed to 6"
		said, want := strings.Fields(strings.ToLower(q)), strings.Fields(strings.ReplaceAll(strings.ToLower(name), "-", " "))
		return len(want) > 1 && !slices.ContainsFunc(want, func(w string) bool { return !slices.Contains(said, w) })
	case "volume":
		q := phrasal.ReplaceAllString(q, "")
		return alone.MatchString(q) || sound.MatchString(q) && (more.MatchString(q) || number.MatchString(q)) || music.MatchString(q) && moves.MatchString(q)
	case "mute", "unmute":
		return mutes.MatchString(q)
	case "screen":
		if room.MatchString(q) && !rx(`screen|display|monitor`).MatchString(q) {
			return false
		}
		return lit.MatchString(q) && !strings.Contains(q, "light") || light.MatchString(q) && (more.MatchString(q) || number.MatchString(q))
	case "program-volume":
		words := strings.Fields(name)
		if n := len(words); n > 1 {
			words = words[:n-1] // the last is the level
		}
		return names(q, strings.Join(words, " ")) && (more.MatchString(q) || number.MatchString(q) || mutes.MatchString(q))
	case "mic":
		return mic.MatchString(q) && (onOff.MatchString(q) || more.MatchString(q) || number.MatchString(q))
	case "bluetooth":
		return strings.Contains(q, "bluetooth") && onOff.MatchString(q)
	case "awake":
		return awake.MatchString(q) && hold.MatchString(q)
	case "quiet":
		return quiet.MatchString(q) && (hold.MatchString(q) || onOff.MatchString(q) || number.MatchString(q))
	case "remind":
		return (remind.MatchString(q) || diary.MatchString(q) && saves.MatchString(q) || dated.MatchString(q) && day.MatchString(q) || books.MatchString(q)) && !undoes.MatchString(q)
	case "session":
		return timed.MatchString(q)
	case "lock":
		return locks.MatchString(q) && !not.MatchString(q)
	case "sleep":
		return sleeps.MatchString(q) && !not.MatchString(q)
	case "finished":
		return did.MatchString(q) && !not.MatchString(q)
	case "make":
		return makes.MatchString(q) && filed.MatchString(q)
	case "draw":
		// "make the living room blue" asks for no picture
		return draws.MatchString(q) || makes.MatchString(q) && pictured.MatchString(q)
	case "music-play":
		return !not.MatchString(q) && opens.MatchString(q) && (tune.MatchString(q) || names(q, name))
	case "music-pause":
		return regexp.MustCompile(`\b(?:pause|unpause|resume)\b`).MatchString(q) || tune.MatchString(q) && rx(`stop|go on|continue|carry on`).MatchString(q)
	case "music-next":
		return rx(`skip|next`).MatchString(q) && (tune.MatchString(q) || rx(`skip (?:this|it|that)|skip`).MatchString(q))
	case "music-previous":
		return rx(`previous|last|before|back`).MatchString(q) && tune.MatchString(q)
	case "music-stop":
		return tune.MatchString(q) && (closes.MatchString(q) || rx(`turn off|switch off|turn .* off`).MatchString(q))
	case "ollama-free":
		return frees.MatchString(q) && (rx(`models?|memory|vram|graphics`).MatchString(q) || names(q, name))
	case "layout":
		return layout.MatchString(q) && (places.MatchString(q) || names(q, name))
	case "layout-keep":
		return layout.MatchString(q) && keeps.MatchString(q)
	case "phone":
		return strings.Contains(q, "phone") && !not.MatchString(q)
	case "project-stop":
		return closes.MatchString(q) && (names(q, name) || strings.Contains(q, "project"))
	case "vps-connect":
		return joins.MatchString(q) && rx(`server|vps|drive`).MatchString(q)
	case "answer", "none", "page", "show", "skill", "files", "put-away", "web", "sharing", "music-now", "ollama-loaded", "ollama-models", "tailscale-status":
		return true // it only shows something, or its own question comes first
	}
	return false // a step with no rule here is asked about, so a new one never runs on a guess
}

// bare says whether the words are only the thing's name, politely: "spotify please", "work mode".
func bare(q, name string) bool {
	q = polite.ReplaceAllString(q, "")
	q = strings.TrimSpace(polite.ReplaceAllString(q, ""))
	return names(q, name) && len(strings.Fields(q)) <= len(strings.Fields(name))
}
