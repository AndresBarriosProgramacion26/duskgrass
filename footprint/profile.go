// Package footprint is the person's digital profile (the folder can't be called profile: that name is ignored, for private data): the accounts they have, what is wrong with any of them, and the
// requests they make to be forgotten. It is kept on this PC and nothing here sends anything anywhere. It never keeps a
// password: an imported file's passwords are only compared with each other and dropped.
package footprint

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"io"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
)

// The states of an account.
const (
	Keep  = ""      // in use
	Leave = "leave" // the person wants it gone
	Gone  = "gone"  // they closed it
)

// Account is one place the person has signed up.
type Account struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Site     string `json:"site,omitempty"`  // its domain
	Login    string `json:"login,omitempty"` // the email or name it signs in with
	State    string `json:"state,omitempty"`
	Shared   int    `json:"shared,omitempty"`   // how many other accounts had the same password at the last import
	Weak     bool   `json:"weak,omitempty"`     // its password was short or common at the last import
	Breached string `json:"breached,omitempty"` // the day of a known leak at that site that took passwords
}

// Request is one letter asking a company to forget, or to say what it holds.
type Request struct {
	ID      string    `json:"id"`
	Account string    `json:"account"`
	Name    string    `json:"name"`
	To      string    `json:"to"`
	Kind    string    `json:"kind"` // erasure or access
	Made    time.Time `json:"made"`
	Sent    time.Time `json:"sent,omitzero"` // when the person said they sent it
	Done    bool      `json:"done,omitempty"`
}

// Due is when an answer is owed: a month, as the European law has it.
func (r Request) Due() time.Time {
	if r.Sent.IsZero() {
		return time.Time{}
	}
	return r.Sent.AddDate(0, 1, 0)
}

// Late says whether that day has passed without an answer.
func (r Request) Late(now time.Time) bool { return !r.Done && !r.Sent.IsZero() && now.After(r.Due()) }

// Profile is the whole of it, as it is kept.
type Profile struct {
	Accounts []Account `json:"accounts"`
	Requests []Request `json:"requests"`
	Leaks    time.Time `json:"leaks,omitzero"` // when the list of known leaks was last compared
}

const (
	mostAccounts = 3000
	mostCSV      = 8 << 20
)

// plain keeps a name from a file or a site on one line, with nothing hidden in it, and short.
func plain(s string, most int) string {
	s = strings.Map(func(c rune) rune {
		if unicode.IsSpace(c) {
			return ' '
		}
		if !unicode.IsPrint(c) && c != '\u200d' {
			return -1
		}
		return c
	}, s)
	r := []rune(strings.Join(strings.Fields(s), " "))
	return string(r[:min(len(r), most)])
}

func key(parts ...string) string {
	h := sha256.Sum256([]byte(strings.ToLower(strings.Join(parts, "\x00"))))
	return hex.EncodeToString(h[:6])
}

// Site is the domain an address is on, or "".
func Site(address string) string {
	address = strings.TrimSpace(address)
	if address == "" {
		return ""
	}
	if !strings.Contains(address, "://") {
		address = "https://" + address
	}
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" {
		return ""
	}
	h := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	if !strings.Contains(h, ".") || strings.Trim(h, "0123456789.") == "" { // a router or a PC at home is no account
		return ""
	}
	return h
}

// Add puts an account in, or fills the blanks of the one that is there. It says whether it is new.
func (p *Profile) Add(a Account) bool {
	a.Name, a.Login, a.Site = plain(a.Name, 60), plain(a.Login, 100), plain(a.Site, 100)
	if a.Name == "" {
		a.Name = a.Site
	}
	if a.Name == "" {
		return false
	}
	at := a.Site
	if at == "" {
		at = a.Name
	}
	a.ID = key(at, a.Login)
	if i := slices.IndexFunc(p.Accounts, func(x Account) bool { return x.ID == a.ID }); i >= 0 {
		p.Accounts[i].Shared, p.Accounts[i].Weak = a.Shared, a.Weak
		return false
	}
	if len(p.Accounts) >= mostAccounts {
		return false
	}
	p.Accounts = append(p.Accounts, a)
	sort.SliceStable(p.Accounts, func(i, j int) bool { return strings.ToLower(p.Accounts[i].Name) < strings.ToLower(p.Accounts[j].Name) })
	return true
}

var common = []string{"password", "123456", "12345678", "123456789", "qwerty", "111111", "iloveyou", "abc123", "password1", "letmein", "welcome", "admin", "monkey", "dragon"}

// Import reads the file a browser or a password manager writes when asked to export its sign-ins. It takes the site and
// the name signed in with. A password is looked at only to say that it is weak or used twice, and is not kept.
func (p *Profile) Import(r io.Reader) (added int, err error) {
	c := csv.NewReader(io.LimitReader(r, mostCSV))
	c.FieldsPerRecord, c.LazyQuotes = -1, true
	head, err := c.Read()
	if err != nil {
		return 0, errors.New("That file could not be read")
	}
	col := func(names ...string) int {
		return slices.IndexFunc(head, func(h string) bool {
			return slices.Contains(names, strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\ufeff"))))
		})
	}
	site, login, pass, name := col("url", "login_uri", "website", "web site", "login url"), col("username", "login_username", "login", "user name", "email"), col("password", "login_password"), col("name", "title", "account")
	if site < 0 || login < 0 {
		return 0, errors.New("That doesn't look like a list of sign-ins: it has no site and user name columns")
	}
	at := func(row []string, i int) string {
		if i < 0 || i >= len(row) {
			return ""
		}
		return row[i]
	}
	type found struct {
		a    Account
		pass [32]byte
		has  bool
	}
	var l []found
	uses := map[[32]byte]map[string]bool{} // the sites each password is used on
	for len(l) < 2*mostAccounts {
		row, err := c.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return 0, errors.New("That file is broken part of the way through, so nothing was taken from it")
		}
		f := found{a: Account{Name: at(row, name), Site: Site(at(row, site)), Login: at(row, login)}}
		if f.a.Site == "" {
			continue
		}
		if w := at(row, pass); w != "" {
			f.has, f.pass = true, sha256.Sum256([]byte(w))
			f.a.Weak = len([]rune(w)) < 8 || slices.Contains(common, strings.ToLower(w))
			if uses[f.pass] == nil {
				uses[f.pass] = map[string]bool{}
			}
			uses[f.pass][f.a.Site] = true
		}
		l = append(l, f)
	}
	for _, f := range l {
		if f.has {
			f.a.Shared = len(uses[f.pass]) - 1
		}
		if p.Add(f.a) {
			added++
		}
	}
	return added, nil
}

// Set changes what the person wants of one account. "forget" takes it off the list, which touches nothing at the site.
func (p *Profile) Set(id, state string) error {
	i := slices.IndexFunc(p.Accounts, func(a Account) bool { return a.ID == id })
	if i < 0 {
		return errors.New("That account is not on the list")
	}
	switch state {
	case "forget":
		p.Accounts = slices.Delete(p.Accounts, i, i+1)
	case "keep":
		p.Accounts[i].State = Keep
	case Leave, Gone:
		p.Accounts[i].State = state
	default:
		return errors.New("Unknown state")
	}
	return nil
}
