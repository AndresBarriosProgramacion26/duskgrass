package guests

import (
	"slices"
	"testing"
)

func TestFind(t *testing.T) {
	l := []App{{"Maps", "a.maps"}, {"Maps Go", "a.go"}, {"WhatsApp Business", "a.wa"}}
	if a, err := Find(l, "maps"); err != nil || a.ID != "a.maps" {
		t.Error("the whole name wins", a, err)
	}
	if a, err := Find(l, "whats"); err != nil || a.ID != "a.wa" {
		t.Error("a part only one has", a, err)
	}
	if _, err := Find(l, "ap"); err != ErrMany {
		t.Error("a part several have", err)
	}
	if _, err := Find(l, ""); err != ErrNone {
		t.Error("no name", err)
	}
}

// The layout is the one scrcpy's own source writes.
func TestReadPhoneApps(t *testing.T) {
	out := "[server] INFO: List of apps:\r\n" +
		" * Camera                         com.example.camera\r\n" +
		" - Example Chat                   com.example.chat\r\n" +
		" - An App With A Very Long Name Indeed\r\n                                   com.example.long\r\n" +
		"INFO: done\r\n"
	want := []App{{"Camera", "com.example.camera"}, {"Example Chat", "com.example.chat"}, {"An App With A Very Long Name Indeed", "com.example.long"}}
	if got := readApps(out); !slices.Equal(got, want) {
		t.Error(got)
	}
}
