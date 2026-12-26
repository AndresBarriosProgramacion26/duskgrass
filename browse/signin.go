package browse

import (
	"context"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
)

// A fake sign-in page looks like the real one. What gives it away is that the person has never signed in there, so the
// screen says so while a password box is being filled in. Only the site is looked at, never what is typed, and the list
// of sites stays on this PC.

// SignIn is the warning on the screen.
type SignIn struct {
	Site string `json:"site"`
}

func (b *Browser) sitesFile() string { return filepath.Join(filepath.Dir(b.file), "sites.json") }

func (b *Browser) known(site string) bool {
	var sites []string
	load(b.sitesFile(), &sites)
	return slices.Contains(sites, site)
}

// watchSignIn looks at the page in front. A warning stays for as long as the tab is on that site.
func (b *Browser) watchSignIn(ctx context.Context, t *tab, address string) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" {
		t.signIn = nil
		return
	}
	site := strings.ToLower(u.Host)
	if t.signIn != nil && t.signIn.Site != site {
		t.signIn = nil
	}
	if b.known(site) {
		t.signIn = nil
		return
	}
	var at string
	if t.signIn != nil || NewPage(t.view).eval(ctx, "signin", &at) != nil {
		return
	}
	if at == u.Scheme+"://"+site {
		t.signIn = &SignIn{Site: site}
	}
}

// know remembers that the person signs in on the site that is being warned about.
func (b *Browser) know(t *tab, site string) {
	if t == nil || t.signIn == nil || t.signIn.Site != site {
		return // the tab has moved on since the button was drawn
	}
	var sites []string
	load(b.sitesFile(), &sites)
	if !slices.Contains(sites, site) && save(b.sitesFile(), append(sites, site)) != nil {
		b.note = "That could not be saved, so the warning will come again"
		return
	}
	t.signIn = nil
}

func (b *Browser) forgetSites() { save(b.sitesFile(), []string{}) }
