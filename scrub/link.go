package scrub

import (
	"net/url"
	"strings"
)

// the tags that only say who sent you and from where
var trackers = map[string]bool{"fbclid": true, "gclid": true, "dclid": true, "gbraid": true, "wbraid": true, "msclkid": true, "yclid": true, "twclid": true, "ttclid": true,
	"igshid": true, "igsh": true, "mc_cid": true, "mc_eid": true, "_hsenc": true, "_hsmi": true, "mkt_tok": true, "oly_anon_id": true, "oly_enc_id": true, "vero_id": true,
	"ref_src": true, "ref_url": true, "_ga": true, "_gl": true, "s_cid": true, "wickedid": true, "li_fat_id": true, "epik": true, "srsltid": true}

// tags that are only that on these sites
var theirs = map[string][]string{"youtube.com": {"si", "feature", "pp"}, "youtu.be": {"si", "feature"}, "spotify.com": {"si"}, "x.com": {"s", "t"}, "twitter.com": {"s", "t"}}

// Link gives the address without the tracking tags, and whether anything was taken. What is not a web address is left.
func Link(s string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" || u.RawQuery == "" {
		return s, false
	}
	host := strings.ToLower(u.Hostname())
	also := map[string]bool{}
	for site, l := range theirs {
		if host == site || strings.HasSuffix(host, "."+site) {
			for _, p := range l {
				also[p] = true
			}
		}
	}
	// the rest is kept byte for byte, in its order: a signed address breaks if it is written anew
	var kept []string
	cut := false
	for _, part := range strings.Split(u.RawQuery, "&") {
		name, _, _ := strings.Cut(part, "=")
		if n, err := url.QueryUnescape(name); err == nil && (trackers[strings.ToLower(n)] || strings.HasPrefix(strings.ToLower(n), "utm_") || also[n]) {
			cut = true
			continue
		}
		kept = append(kept, part)
	}
	if !cut {
		return s, false
	}
	u.RawQuery = strings.Join(kept, "&")
	u.ForceQuery = false
	return u.String(), true
}
