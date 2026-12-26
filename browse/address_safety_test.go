package browse

import (
	"context"
	"errors"
	"net"
	"testing"
)

// The web view reads wide letters and other dots as plain ones, so the filter for an AI has to as well.
func TestAnAIIsNotFooledByLookalikeAddresses(t *testing.T) {
	for _, a := range []string{
		"http://192.168.1。1/", "http://10｡0.0.1/", "http://１２７.0.0.1/", "http://①②⑦.0.0.1/", "http://ｌｏｃａｌｈｏｓｔ/",
		"http://nas.ｌａｎ:8080/", "http://printer。local/", "http://na\u00ads.lan/", "http://my-pc.ts\u200b.net/",
	} {
		if _, ok := web(a); ok {
			t.Errorf("%q was taken for a page out on the net", a)
		}
	}
	u, ok := web("https://аpple.com/") // the first letter is Cyrillic
	if !ok || u.Hostname() != "xn--pple-43d.com" {
		t.Error("a lookalike name must show as what it is:", u)
	}
	for _, a := range []string{"https://r3---sn-ab.example.com/", "https://example.com:8443/a?b=c", "https://[2606:4700:4700::1111]/", "https://bücher.de/"} {
		if _, ok := web(a); !ok {
			t.Errorf("%q was refused", a)
		}
	}
}

func TestANameThatLeadsHomeIsRefused(t *testing.T) {
	was := lookup
	defer func() { lookup = was }()
	lookup = func(_ context.Context, host string) ([]net.IP, error) {
		switch host {
		case "inward.example":
			return []net.IP{net.ParseIP("93.184.216.34"), net.ParseIP("127.0.0.1")}, nil
		case "out.example":
			return []net.IP{net.ParseIP("93.184.216.34")}, nil
		}
		return nil, errors.New("no such name")
	}
	for host, want := range map[string]bool{"inward.example": true, "out.example": false, "gone.example": false} {
		u, _ := web("http://" + host + "/")
		if leadsHome(context.Background(), u) != want {
			t.Error(host)
		}
	}
}

func TestCleanTakesOnlyTrackers(t *testing.T) {
	for in, want := range map[string]string{
		"https://shop.example/x?id=7&utm_source=mail&fbclid=abc#top": "https://shop.example/x?id=7#top",
		"https://shop.example/x?GCLID=1":                             "https://shop.example/x",
		"https://shop.example/x?q=a+b%20c&ref=me":                    "https://shop.example/x?q=a+b%20c&ref=me",
		"https://shop.example/#/a?utm_source=1":                      "https://shop.example/#/a?utm_source=1",
		"about:blank?utm_source=1":                                   "about:blank?utm_source=1",
	} {
		if got := Clean(in); got != want {
			t.Errorf("Clean(%q) = %q, want %q", in, got, want)
		}
	}
}
