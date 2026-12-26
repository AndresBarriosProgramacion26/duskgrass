package blocks

import (
	"encoding/json"
	"regexp"
)

var (
	byHand  = regexp.MustCompile(`(?i)\b(slider|dial)s?\b`)
	ofThese = regexp.MustCompile(`(?i)\b(volume|sound|loud\w*|bright\w*)\b`)
	about   = regexp.MustCompile(`(?i)\b(how (do|to|can)|why|fix|broken|stuck|missing|search)\b`)
)

// Named says that the words themselves ask for one of the two controls a panel has, so no model is asked: one that reads
// "give me a volume slider" tends to set a level. "Slider" or "dial" alone says too little, as in dialling a phone or a
// slider that is broken, so it takes the word for the sound or the brightness too.
func Named(q string) bool {
	return byHand.MatchString(q) && ofThese.MatchString(q) && !about.MatchString(q)
}

// WantsRules is what the AI is told for that one question.
const WantsRules = `The owner of a PC typed a request into its one box. Say what they should get back.
panel: something new drawn on the screen for them to read through or work with. It is a panel when they want any of: things set side by side or weighed up; a graph; a list of things to take, buy or check; how to do something, step by step; a plan; a sheet of facts or figures; to be asked questions; ideas or choices offered to them; buttons, a slider or a dial put on the screen for them to use, whatever it is for; a picture of how full the memory or disks are
command: the PC itself changes something now, with nothing to read: opens, plays or switches to something, sets a level up, down or to a number, silences, reminds, times, tidies, sends, deletes or buys. A request that names the level wanted is this one; a request for a slider or dial to move by hand is not
look: their own things, shown where they already are: what is waiting or due, their server, privacy, settings, files, what starts with the PC; or a search of the web
words: a sentence or two answers it: what something means, who, when, or a sum`

// WantsSchema holds the answer to one of the four.
var WantsSchema = json.RawMessage(`{"type":"object","properties":{"want":{"type":"string","enum":["panel","command","look","words"]}},"required":["want"]}`)

// Wanted says whether that answer asks for a panel. Anything else, and anything unreadable, goes the usual way.
func Wanted(said string) bool {
	var a struct{ Want string }
	return json.Unmarshal([]byte(said), &a) == nil && a.Want == "panel"
}
