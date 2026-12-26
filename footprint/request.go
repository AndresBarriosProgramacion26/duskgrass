package footprint

import (
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"
)

/* Letters. Duskgrass writes them and the person's own mail program sends them, if the person presses send there. */

// Letter is the request in words. It names no law as binding, because which one holds depends on where both sides are.
func Letter(kind, company, login string) (subject, body string) {
	who := "the account that signs in with " + login
	if login == "" {
		who = "my account and any data about me"
	}
	if kind == "access" {
		return "Request for a copy of my personal data",
			"Hello " + company + ",\n\nPlease send me a copy of the personal data you hold about " + who + ": what it is, where it came from, what you use it for, who you have given it to and how long you keep it.\n\n" +
				"If the GDPR, the UK GDPR, the CCPA or another data protection law applies, please treat this as a request under it. Please answer within one month.\n\nThank you"
	}
	return "Request to delete my account and personal data",
		"Hello " + company + ",\n\nPlease close " + who + " and delete the personal data you hold about me, including copies held by others on your behalf. Please stop using it and do not sell or share it.\n\n" +
			"If the GDPR, the UK GDPR, the CCPA or another data protection law applies, please treat this as a request under it. If you must keep something, say what, why and for how long. Please answer within one month.\n\nThank you"
}

// Mailto opens the person's mail program with the letter written and nothing sent.
func Mailto(to, subject, body string) string {
	q := strings.ReplaceAll(url.Values{"subject": {subject}, "body": {body}}.Encode(), "+", "%20")
	return "mailto:" + url.PathEscape(to) + "?" + q
}

// Draft notes a request for an account and gives the address that opens it as a mail.
func (p *Profile) Draft(account, kind string, now time.Time) (mailto string, err error) {
	if kind != "access" {
		kind = "erasure"
	}
	i := slices.IndexFunc(p.Accounts, func(a Account) bool { return a.ID == account })
	if i < 0 {
		return "", errors.New("That account is not on the list")
	}
	a := p.Accounts[i]
	e, _ := Lookup(a.Site)
	to := e.Privacy
	if to == "" {
		to = e.Mail
	}
	if to == "" {
		return "", errors.New("No address is known for " + a.Name + ". Look for its privacy page")
	}
	id := key(a.ID, kind)
	if !slices.ContainsFunc(p.Requests, func(r Request) bool { return r.ID == id }) {
		p.Requests = append(p.Requests, Request{ID: id, Account: a.ID, Name: a.Name, To: to, Kind: kind, Made: now})
	}
	subject, body := Letter(kind, a.Name, a.Login)
	return Mailto(to, subject, body), nil
}

// Mark records what the person says became of a request: sent, done, or drop.
func (p *Profile) Mark(id, what string, now time.Time) error {
	i := slices.IndexFunc(p.Requests, func(r Request) bool { return r.ID == id })
	if i < 0 {
		return errors.New("There is no such request")
	}
	switch what {
	case "sent":
		p.Requests[i].Sent = now
	case "done":
		p.Requests[i].Done = true
	case "drop":
		p.Requests = slices.Delete(p.Requests, i, i+1)
	default:
		return errors.New("Unknown step")
	}
	return nil
}
