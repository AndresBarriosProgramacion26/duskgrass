package services

import (
	"net/url"
	"strings"
	"testing"
)

func TestList(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range List {
		u, err := url.Parse(s.URL)
		if err != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || !strings.Contains(u.Host, ".") {
			t.Error(s.Name, "has a bad address")
		}
		for _, n := range append([]string{strings.ToLower(s.Name)}, s.Also...) {
			if seen[n] || n != strings.ToLower(n) {
				t.Error(n, "is taken twice, or has a capital")
			}
			seen[n] = true
		}
	}
}

func TestFind(t *testing.T) {
	for said, want := range map[string]string{"whatsapp": "WhatsApp", " Gmail ": "Gmail", "teams": "Microsoft Teams", "twitter": "X"} {
		if s, ok := Find(said); !ok || s.Name != want {
			t.Error(said, "gave", s.Name)
		}
	}
	for _, no := range []string{"", "whats", "google", "evil.example"} {
		if s, ok := Find(no); ok {
			t.Error(no, "opened", s.Name)
		}
	}
}
