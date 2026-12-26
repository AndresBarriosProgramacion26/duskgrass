package footprint

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
)

/* Known leaks. Have I Been Pwned publishes the list of sites that lost data, with no key and nothing asked about anybody.
   The whole list is fetched and compared here, so nobody learns which sites the person uses. */

// LeakList is where it is.
const LeakList = "https://haveibeenpwned.com/api/v3/breaches"

// Compare marks the accounts whose site lost passwords, and gives how many are marked.
func (p *Profile) Compare(list []byte, now time.Time) (int, error) {
	var all []struct {
		Domain      string   `json:"Domain"`
		BreachDate  string   `json:"BreachDate"`
		DataClasses []string `json:"DataClasses"`
		Fabricated  bool     `json:"IsFabricated"`
		Spam        bool     `json:"IsSpamList"`
	}
	if json.Unmarshal(list, &all) != nil || len(all) == 0 {
		return 0, errors.New("The list of known leaks could not be read")
	}
	last := map[string]string{} // by site, the newest
	for _, b := range all {
		d := strings.ToLower(b.Domain)
		if d == "" || b.Fabricated || b.Spam {
			continue
		}
		for _, c := range b.DataClasses {
			if c == "Passwords" && b.BreachDate > last[d] {
				last[d] = plain(b.BreachDate, 10)
			}
		}
	}
	n := 0
	for i, a := range p.Accounts {
		for s := a.Site; strings.Contains(s, "."); _, s, _ = strings.Cut(s, ".") {
			if day, ok := last[s]; ok {
				p.Accounts[i].Breached = day
				n++
				break
			}
		}
	}
	p.Leaks = now
	return n, nil
}
