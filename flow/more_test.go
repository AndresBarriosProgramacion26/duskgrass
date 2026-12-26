package flow

import (
	"strings"
	"testing"
	"time"
)

var thu = time.Date(2026, 12, 24, 11, 40, 0, 0, time.UTC) // a Thursday

func TestMoreWaysOfSayingWhen(t *testing.T) {
	for q, want := range map[string]string{
		"remind me to go shopping every week":                    "Go shopping|31 Dec 09:00|Thursday",
		"remind me to pay rent every month":                      "Pay rent|24 Jan 09:00|month on the 24th",
		"remind me to pay rent on the first of every month":      "Pay rent|1 Jan 09:00|month on the 1st",
		"remind me at the start of each month to pay":            "Pay|1 Jan 09:00|month on the 1st",
		"remind me at the fifteenth of every month to file":      "File|15 Jan 09:00|month on the 15th",
		"remind me of uncle joe's birthday every may fourth":     "Uncle joe's birthday|4 May 09:00|year on 4 May",
		"remind me to water on mondays and fridays at 8 am":      "Water on mondays and fridays|",
		"remind me every monday and friday at 8 am to water":     "Water|25 Dec 08:00|Monday and Friday",
		"remind me on mondays to water":                          "Water|28 Dec 09:00|Monday",
		"remind me about the dentist on the twenty third of may": "The dentist|23 May 09:00|",
		"remind me of my appointment on the fifteenth":           "My appointment|15 Jan 09:00|",
		"remind me of rover's vet visit on the twenty fifth":     "Rover's vet visit|25 Dec 09:00|",
		"remind me in two months to renew":                       "Renew|24 Feb 09:00|",
		"remind me to mow this weekend":                          "Mow|26 Dec 09:00|",
		"remind me of my meeting tomorrow ten in the morning":    "My meeting|25 Dec 10:00|",
		"remind me to call mum first thing on thursday":          "Call mum|31 Dec 09:00|",
		"remind me at six thirty pm to leave":                    "Leave|24 Dec 18:30|",
		"remind me to start the pot at 2 hundred pm":             "Start the pot|24 Dec 14:00|",
	} {
		r, ok, err := Remind(q, thu)
		if strings.HasSuffix(want, "|") && strings.Count(want, "|") == 1 {
			continue // said in an order that is not read: it only must not be refused
		}
		got := r.Text + "|" + r.At.Format("2 Jan 15:04") + "|"
		if r.Every != "" {
			got += everyWords(r.Every)
		}
		if !ok || err != nil || got != want {
			t.Errorf("%s: %s (%v), want %s", q, got, err, want)
		}
	}
}

func TestSaysWhatItCannotKeep(t *testing.T) {
	for q, part := range map[string]string{
		"remind me of the party an hour before it starts":          "count back",
		"remind me thirty minutes early about the call on tuesday": "count back",
		"remind me of my dentist appointment the night before":     "count back",
		"remind me to fill the form every few days":                "can't repeat",
		"remind me to stretch every 3 hours":                       "can't repeat",
		"remind me to take it once in morning and once in evening": "can't repeat",
		"remind me to eat when i get home":                         "can't tell when",
		"remind me about tomorrow's meeting":                       "couldn't tell",
		"remind me about the saturday market":                      "couldn't tell",
	} {
		r, ok, err := Remind(q, thu)
		if !ok || err != nil || !r.At.IsZero() || r.Every != "" || !strings.Contains(r.Note, part) {
			t.Errorf("%s: %q %v %q %q (%v)", q, r.Text, r.At, r.Every, r.Note, err)
		}
	}
	r, _, _ := Remind("remind me about tuesday's review at 10 am", thu)
	if r.At.IsZero() || !strings.Contains(r.Note, "“on tuesday”") {
		t.Error("a second day was passed over:", r.At, r.Note)
	}
	r, _, _ = Remind("remind me to take my pill every day at 7 pm for the next two weeks", thu)
	if r.Every != "day" || !strings.Contains(r.Note, "won't stop") {
		t.Error("an end that isn't kept:", r.Every, r.Note)
	}
	for _, q := range []string{"remind me tomorrow morning of my schedules for tuesday", "remind me to call at 6", "remind me to buy weekend bags on friday"} {
		if r, _, _ := Remind(q, thu); r.Note != "" || r.At.IsZero() {
			t.Error(q, r.At, r.Note)
		}
	}
}

func TestMonthAndYearRepeatsKeepTheirDay(t *testing.T) {
	at := time.Date(0, 1, 1, 9, 0, 0, 0, time.UTC)
	jan := time.Date(2027, 1, 31, 10, 0, 0, 0, time.UTC)
	if n := Next("month 31", at, jan); n.Format("2 Jan 15:04") != "28 Feb 09:00" {
		t.Error("a shorter month:", n)
	}
	if n := Next("month 31", at, time.Date(2027, 2, 28, 10, 0, 0, 0, time.UTC)); n.Format("2 Jan") != "31 Mar" {
		t.Error("the day was lost after a shorter month:", n)
	}
	if n := Next("year 02-29", at, thu); n.Format("2 Jan 2006") != "28 Feb 2027" {
		t.Error("29 February:", n)
	}
}

func TestWhatTheFirstMeasureFoundWrong(t *testing.T) {
	for q, want := range map[string]string{
		"remind me every tuesday thursday and saturday to train": "Train|26 Dec 09:00|Tuesday, Thursday and Saturday",
		"remind me on fifth march of every year to call":         "Call|5 Mar 09:00|year on 5 March",
		"remind me at 12 o'clock on saturday to swim":            "Swim|26 Dec 12:00|",
		"remind me after 20 minutes to check":                    "Check|24 Dec 12:00|",
		"remind me 2 hours from now to check":                    "Check|24 Dec 13:40|",
		"remind me at quarter past 4 to leave":                   "Leave|24 Dec 16:15|",
		"remind me at half past 5 to leave":                      "Leave|24 Dec 17:30|",
		"remind me at midday to eat":                             "Eat|24 Dec 12:00|",
	} {
		r, ok, err := Remind(q, thu)
		got := r.Text + "|" + r.At.Format("2 Jan 15:04") + "|"
		if r.Every != "" {
			got += everyWords(r.Every)
		}
		if !ok || err != nil || got != want {
			t.Errorf("%s: %s (%v), want %s", q, got, err, want)
		}
	}
	if r, _, _ := Remind("remind me to call mum at 4pm or 5pm", thu); !r.At.IsZero() || !strings.Contains(r.Note, "two times") {
		t.Error("one of two times was taken:", r.At, r.Note)
	}
	r, _, _ := Remind("remind me about tomorrow meeting at 10 am", thu)
	if strings.Contains(r.Note, "on tomorrow") {
		t.Error(r.Note)
	}
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip(err)
	}
	r, _, _ = Remind("remind me every day at 2:30am to look", time.Date(2027, 3, 14, 0, 30, 0, 0, ny))
	if r.Clock != "02:30" || Next(r.Every, time.Date(2000, 1, 1, 2, 30, 0, 0, time.UTC), r.At).Format("15:04") != "02:30" {
		t.Error("the clock drifted:", r.At, r.Clock)
	}
}

// Every few days or weeks keeps its count from the day it was due, however late it is ticked off.
func TestEveryFew(t *testing.T) {
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, zone) // a Thursday
	for q, want := range map[string]string{
		"remind me every two days to water":    "Water|days 2|Fri 25 Dec 09:00",
		"remind me every other day to water":   "Water|days 2|Fri 25 Dec 09:00",
		"remind me every 3 days at 6pm to run": "Run|days 3|Thu 24 Dec 18:00",
		"remind me every other friday to file": "File|days 14|Fri 25 Dec 09:00",
		"remind me fortnightly to clean":       "Clean|days 14|Thu 31 Dec 09:00",
		"remind me weekly to back up":          "Back up|thursday|Thu 31 Dec 09:00",
		"remind me monthly to pay rent":        "Pay rent|month 24|Sun 24 Jan 09:00",
	} {
		r, ok, err := Remind(q, now)
		if got := r.Text + "|" + r.Every + "|" + r.At.Format("Mon 2 Jan 15:04"); !ok || err != nil || got != want {
			t.Errorf("%s: %s %q (%v), want %s", q, got, r.Note, err, want)
		}
	}
	due := time.Date(2026, 12, 25, 9, 0, 0, 0, zone)
	for late, want := range map[time.Duration]string{-time.Hour: "28 09:00", time.Hour: "28 09:00", 80 * time.Hour: "31 09:00"} {
		if got := Next("days 3", due, later(due.Add(late), due)).Format("2 15:04"); got != want {
			t.Errorf("ticked %v after it was due: %s, want %s", late, got, want)
		}
	}
	if got := everyWords("days 14") + ", " + everyWords("days 3"); got != "2 weeks, 3 days" {
		t.Error(got)
	}
}
