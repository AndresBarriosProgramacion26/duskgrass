package browse

import (
	"context"
	"net"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/idna"
)

// Search is where words that are not an address go.
var Search = "https://duckduckgo.com/?q="

// Address turns what was typed or said into an address: a site if it looks like one, else a search.
func Address(said string) string {
	s := strings.TrimSpace(said)
	l := strings.ToLower(s)
	if strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://") {
		return s
	}
	if !strings.ContainsAny(s, " \t\n") {
		// this computer and the home network have no certificates to speak of
		if u, err := url.Parse("http://" + s); err == nil && u.User == nil {
			if ip := net.ParseIP(u.Hostname()); strings.EqualFold(u.Hostname(), "localhost") || ip != nil && (ip.IsLoopback() || ip.IsPrivate()) {
				return u.String()
			}
		}
		if u, err := url.Parse("https://" + s); err == nil && u.User == nil {
			h := u.Hostname()
			if i := strings.LastIndexByte(h, '.'); i > 0 && len(h)-i > 2 && !strings.ContainsAny(h[i:], "0123456789") || net.ParseIP(h) != nil {
				return u.String()
			}
		}
	}
	return Search + url.QueryEscape(s)
}

// the range private networks such as Tailscale use for their own machines
var shared = &net.IPNet{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)}

// asBrowser reads a host name the way the web view will: wide and circled letters and dots become plain ones, and
// letters nobody sees fall away. A name in another script becomes its xn-- form, so a question can't show a lookalike.
var asBrowser = idna.New(idna.MapForLookup(), idna.Transitional(false), idna.StrictDomainName(false), idna.CheckHyphens(false))

// web gives the parsed address if an AI may go there at all: a web page out on the net, not this computer,
// not the home network, and no file or script.
func web(address string) (*url.URL, bool) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.User != nil {
		return nil, false
	}
	h := u.Hostname()
	if h != "" && !strings.Contains(h, ":") { // a name or an IPv4 address; IPv6 stands in brackets and is read below
		if h, err = asBrowser.ToASCII(h); err != nil {
			return nil, false
		}
		if port := u.Port(); port != "" {
			u.Host = h + ":" + port
		} else {
			u.Host = h
		}
	}
	h = strings.TrimSuffix(strings.ToLower(h), ".")
	if h == "" || h == "localhost" || strings.HasSuffix(h, ".localhost") || strings.HasSuffix(h, ".local") || strings.HasSuffix(h, ".lan") || strings.HasSuffix(h, ".home.arpa") || strings.HasSuffix(h, ".ts.net") {
		return nil, false
	}
	if ip := net.ParseIP(h); ip != nil {
		if !public(ip) {
			return nil, false
		}
	} else if !strings.Contains(h, ".") || strings.Trim(h[strings.LastIndexByte(h, '.')+1:], "0123456789") == "" || strings.HasPrefix(h[strings.LastIndexByte(h, '.')+1:], "0x") {
		return nil, false // a name of the home network, or a number written another way
	}
	return u, true
}

func public(ip net.IP) bool {
	return !(ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsMulticast() || shared.Contains(ip))
}

// lookup asks where a name leads. A test answers for itself.
var lookup = func(ctx context.Context, host string) ([]net.IP, error) {
	return net.DefaultResolver.LookupIP(ctx, "ip", host)
}

// leadsHome says whether a name out on the net points at this computer or the home network, as anyone who owns a name
// can make it do. A name that can't be looked up leads nowhere, and the browser says so itself. This does not stop a name
// that changes its answer between this look and the visit.
func leadsHome(ctx context.Context, u *url.URL) bool {
	if net.ParseIP(u.Hostname()) != nil {
		return false // web has judged the number itself
	}
	ctx, stop := context.WithTimeout(ctx, 3*time.Second)
	defer stop()
	ips, err := lookup(ctx, u.Hostname())
	if err != nil {
		return false
	}
	for _, ip := range ips {
		if !public(ip) {
			return true
		}
	}
	return false
}

// trackers are the parts of an address that only say who followed which link. The page is the same without them.
var trackers = map[string]bool{"fbclid": true, "gclid": true, "gbraid": true, "wbraid": true, "dclid": true, "msclkid": true,
	"yclid": true, "twclid": true, "ttclid": true, "igshid": true, "mc_cid": true, "mc_eid": true, "_hsenc": true, "_hsmi": true,
	"mkt_tok": true, "oly_anon_id": true, "oly_enc_id": true, "vero_id": true}

// Clean takes the trackers out of a web address and leaves every other byte of it as it was.
func Clean(address string) string {
	rest, fragment, hasFragment := strings.Cut(address, "#")
	base, query, ok := strings.Cut(rest, "?")
	l := strings.ToLower(base)
	if !ok || !strings.HasPrefix(l, "http://") && !strings.HasPrefix(l, "https://") {
		return address
	}
	var kept []string
	for _, part := range strings.Split(query, "&") {
		name, _, _ := strings.Cut(part, "=")
		if name = strings.ToLower(name); !trackers[name] && !strings.HasPrefix(name, "utm_") {
			kept = append(kept, part)
		}
	}
	if len(kept) > 0 {
		base += "?" + strings.Join(kept, "&")
	}
	if hasFragment {
		base += "#" + fragment
	}
	return base
}

// Site is the part of an address that a yes is given for.
func Site(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + strings.ToLower(u.Host)
}
