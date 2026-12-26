package router

import "regexp"

/* A web search sends its words to a search site, so what an AI may search for without asking is settled here by a
   fixed rule, from the person's own words. */

// What to do about a web search an AI chose for a request.
const (
	SearchRun    = iota // the person asked for a search
	SearchAsk           // the person did not ask: show the words and ask
	SearchRefuse        // the request is a message or a note, whose words are not for a search site
)

var (
	// the request begins by asking for a search, and not of the person's own things
	searchFirst = regexp.MustCompile(`^(?:(?:hey|ok|okay|please|can you|could you|would you|will you|then|now)[ ,]+)*(?:search|google|bing|look up|web search)\b`)
	searchSome  = regexp.MustCompile(`\b(?:search|google|look(?:\s+\S+){0,3}?\s+up|look up|(?:find|check|look)\b.{0,60}\b(?:online|on the web|on the internet))\b`)
	ownThings   = regexp.MustCompile(`\b(?:search|google|look up|find)\s+(?:in |through )?(?:my|our)\b`)
	// words of writing to someone or keeping something
	writing = regexp.MustCompile(`\b(?:send|message|msg|text|email|e-mail|mail|whatsapp|telegram|signal|dm|tell|reply|write|note|dictate|remember|draft|post|saying|password)\b`)
)

// Search says what to do about a web search for these words of the person's.
func Search(said string) int {
	s := clean(said)
	switch {
	case searchFirst.MatchString(s) && !ownThings.MatchString(s):
		return SearchRun
	case writing.MatchString(s):
		return SearchRefuse
	case searchSome.MatchString(s) && !ownThings.MatchString(s):
		return SearchRun
	}
	return SearchAsk
}
