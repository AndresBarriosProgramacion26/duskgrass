//go:build windows

package main

import "testing"

func TestAServiceOpensOnlyWhereNothingHereHasTheName(t *testing.T) {
	t.Setenv("FIELD_ME", t.TempDir())
	was := apart
	apart = "Test"
	defer func() { apart = was }()
	if s, ok := onlyOnWeb("whatsapp"); !ok || s.URL != "https://web.whatsapp.com/" {
		t.Error("the service is not found by name: ", s, ok)
	}
	if _, ok := onlyOnWeb("no such thing"); ok {
		t.Error("a name that is no service opened one")
	}
}
