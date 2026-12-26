package flow

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	anyLong = regexp.MustCompile(`(?i)\b(?:(?:three quarters|a quarter|quarter) of an hour|a couple of hours|` + long + `)\b`)
	// words that give a time, so that "on" alone would not be what was meant
	timed = regexp.MustCompile(`(?i)\b(?:hours?|hrs?|minutes?|mins?|while|bit|(?:until|till)\s+(?:\d|noon|midnight|one|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve|half|quarter|tonight|tomorrow|the))\b`)
)

// Held puts right the name an AI gave for keeping the PC awake or quiet, from the person's own words. A length they
// said is counted here, because small models write "on", which never ends, or count the minutes wrongly. ok is false
// when they gave a time that can't be counted, and nothing should be done.
func Held(name, said string) (string, bool) {
	n := strings.ToLower(strings.TrimSpace(name))
	_, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSuffix(n, " minutes"), " min"))
	if n == "off" || strings.HasPrefix(n, "until ") || strings.HasPrefix(n, "daily ") || strings.HasPrefix(n, "screen ") {
		return name, true // off, a time of day or a daily plan stays as written
	}
	all := anyLong.FindAllString(said, -1)
	if len(all) == 1 {
		switch s := strings.ToLower(all[0]); {
		case strings.HasPrefix(s, "three quarters"):
			return "45", true
		case strings.HasSuffix(s, "of an hour"):
			return "15", true
		case s == "a couple of hours":
			return "120", true
		default:
			if d, ok := Long(s); ok && d >= 0 {
				return strconv.Itoa(int(d.Minutes())), true
			}
		}
	}
	if err == nil || !timed.MatchString(said) {
		return name, true
	}
	return name, false
}
