package browse

import "testing"

func TestLinksThatChangeSomethingAsk(t *testing.T) {
	for _, k := range []Control{{Name: "Empty trash"}, {Name: "Leave group"}, {Name: "Close account"}, {Name: "Yes", Href: "https://example.com/x?do=del"}, {Name: "Löschen"}, {Name: "Delete"}} {
		if !risky(k) {
			t.Error("unasked:", k.Name)
		}
	}
	for _, k := range []Control{{Name: "Next page", Href: "https://example.com/list?page=2"}, {Name: "Cleveland", Href: "https://example.com/wiki/Cleveland"}} {
		if risky(k) {
			t.Error("asked:", k.Name)
		}
	}
}
