//go:build windows

package main

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"field/plug"
)

// An outside AI that runs elsewhere gets what is on a calendar only after the person has read it and said yes.
func TestOutsideAIAsksBeforeCalendars(t *testing.T) {
	t.Setenv("FIELD_ME", t.TempDir())
	was := apart
	apart = "-test"
	defer func() { apart = was }()
	s := calendarStore()
	get := s.Get
	defer func() { s.Get = get }()
	soon := time.Now().UTC().Add(time.Minute).Format("20060102T150405Z")
	s.Get = func(context.Context, string) ([]byte, error) {
		return []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:x\r\nBEGIN:VEVENT\r\nUID:1\r\nDTSTAMP:20260101T000000Z\r\nSUMMARY:Made up Zebrawood\r\nDTSTART:" + soon + "\r\nDURATION:PT1H\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"), nil
	}
	if err := s.Add(context.Background(), "https://example.invalid/made-up.ics", "Made up", "personal", time.Now()); err != nil {
		t.Fatal(err)
	}
	l := (&hub{}).plugReads()
	i := slices.IndexFunc(l, func(x plug.Tool) bool { return x.Name == "waiting" })
	q, _, err := l[i].Plan(plug.Caller{Name: "a cloud AI"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if q == nil || !strings.Contains(strings.Join(q.Lines, "\n"), "Made up Zebrawood") {
		t.Fatalf("it was not asked about first: %+v", q)
	}
}
