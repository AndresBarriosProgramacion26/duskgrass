// Package after reads the words that may follow a download: what should happen with the file once it is there.
package after

import (
	"regexp"
	"strings"
)

var (
	joins  = regexp.MustCompile(`(?i)^(?:(?:and|then|,)\s+|,)+`)
	places = regexp.MustCompile(`(?i)^(?:put|move|save|keep|file) (?:(?:it|this|that|the file) )?(?:in|into|to|under) (?:my |the )?(.+?)(?: files| folder)?[.!]?$`)
	turns  = regexp.MustCompile(`(?i)^(?:save|keep) (?:(?:it|this|that) )?(?:as|to) `) // "save it as mp3" makes something, it is no place
)

// Words is the request without the words that only join it to the download.
func Words(s string) string {
	return strings.TrimSpace(joins.ReplaceAllString(strings.TrimSpace(s), ""))
}

// Place is the name of the place the file should go to, or empty when the words ask for something else.
func Place(words string) string {
	m := places.FindStringSubmatch(words)
	if m == nil || turns.MatchString(words) || kinds.MatchString(m[1]) {
		return ""
	}
	return m[1]
}

// "put it in a pdf" and "move it to mp3" name a kind of file.
var kinds = regexp.MustCompile(`(?i)^(?:an? |one )?(?:pdf|jpe?g|png|webp|gif|mp3|mp4|m4a|wav|flac|ogg|webm|mkv|zip)$`)
