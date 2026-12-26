package footprint

import (
	"context"
	"strings"
	"testing"
	"time"

	"field/atlas"
)

const export = "\ufeffname,url,username,password,note\n" +
	"Google,https://accounts.google.com/signin,a@example.com,correct-horse-battery,\n" +
	"Shop,https://www.shop.example/login,a@example.com,correct-horse-battery,\n" +
	"Forum,forum.example,someone,123456,\n" +
	"Router,http://192.168.0.1,admin,admin,\n" +
	"App,android://abc@com.example/,x,y,\n"

func TestImport(t *testing.T) {
	var p Profile
	n, err := p.Import(strings.NewReader(export))
	if err != nil || n != 3 {
		t.Fatal(n, err, p.Accounts)
	}
	by := map[string]Account{}
	for _, a := range p.Accounts {
		by[a.Name] = a
	}
	if by["Google"].Shared != 1 || by["Shop"].Shared != 1 || by["Forum"].Shared != 0 || !by["Forum"].Weak || by["Google"].Weak {
		t.Fatal(p.Accounts)
	}
	for _, a := range p.Accounts {
		if strings.Contains(a.Name+a.Site+a.Login+a.ID, "correct-horse") {
			t.Fatal("a password was kept")
		}
	}
	p.Set(by["Forum"].ID, Leave)
	if n, _ := p.Import(strings.NewReader(export)); n != 0 || len(p.Accounts) != 3 {
		t.Fatal("twice", n)
	}
	for _, a := range p.Accounts {
		if a.Name == "Forum" && a.State != Leave {
			t.Fatal("a second import forgot what was wanted")
		}
	}
	if _, err := p.Import(strings.NewReader("a,b\n1,2\n")); err == nil {
		t.Fatal("took a file that is no list of sign-ins")
	}
}

func TestDirectoryAndRequests(t *testing.T) {
	if len(directory()) < 5000 {
		t.Fatal("the list of sites is short", len(directory()))
	}
	e, ok := Lookup("accounts.google.com")
	if !ok || e.Privacy == "" && e.Mail == "" && e.Page == "" {
		t.Fatal(e, ok)
	}
	var p Profile
	p.Add(Account{Site: "google.com", Login: "a@example.com"})
	p.Add(Account{Site: "nobody-knows.example"})
	now := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	var g, x string
	for _, a := range p.Accounts {
		if a.Site == "google.com" {
			g = a.ID
		} else {
			x = a.ID
		}
	}
	m, err := p.Draft(g, "erasure", now)
	if err != nil || !strings.HasPrefix(m, "mailto:") || !strings.Contains(m, "a%40example.com") || strings.Contains(m, "+") {
		t.Fatal(m, err)
	}
	p.Draft(g, "erasure", now)
	if len(p.Requests) != 1 || p.Requests[0].Late(now.AddDate(1, 0, 0)) {
		t.Fatal("a draft that was not sent is owed nothing", p.Requests)
	}
	p.Mark(p.Requests[0].ID, "sent", now)
	if p.Requests[0].Late(now.AddDate(0, 0, 20)) || !p.Requests[0].Late(now.AddDate(0, 0, 40)) {
		t.Fatal(p.Requests[0].Due())
	}
	if _, err := p.Draft(x, "erasure", now); err == nil {
		t.Fatal("made up an address")
	}
}

func TestLeaks(t *testing.T) {
	var p Profile
	p.Add(Account{Site: "login.forum.example"})
	p.Add(Account{Site: "shop.example"})
	list := `[{"Domain":"forum.example","BreachDate":"2019-02-01","DataClasses":["Passwords"]},
	{"Domain":"forum.example","BreachDate":"2024-05-01","DataClasses":["Passwords","Email addresses"]},
	{"Domain":"shop.example","BreachDate":"2024-05-01","DataClasses":["Email addresses"]}]`
	n, err := p.Compare([]byte(list), time.Now())
	if err != nil || n != 1 {
		t.Fatal(n, err)
	}
	for _, a := range p.Accounts {
		if (a.Site == "shop.example") != (a.Breached == "") || a.Breached != "" && a.Breached != "2024-05-01" {
			t.Fatal(p.Accounts)
		}
	}
}

func TestMap(t *testing.T) {
	var p Profile
	p.Add(Account{Site: "google.com", Login: "a@example.com"})
	p.Add(Account{Site: "forum.example", Login: "a@example.com", Weak: true})
	p.Draft(p.Accounts[1].ID, "erasure", time.Now())
	m, err := Source(func() (Profile, error) { return p, nil }).Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	joined := atlas.Join(m)
	identities, links := 0, 0
	for _, n := range m.Nodes {
		if !n.Private {
			t.Error("not private:", n.Name)
		}
		if n.Kind == "identity" {
			identities++
		}
		out, _ := joined.Edges(n.ID)
		links += len(out)
	}
	if identities != 1 || links != 2 {
		t.Fatal(identities, links, m)
	}
	if n, _ := joined.Without().Size(); n != 0 {
		t.Fatal("something of the profile would leave with the map:", n)
	}
}
