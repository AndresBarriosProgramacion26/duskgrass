package inbox

import (
	"testing"
	"time"
)

var now = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

func e(id uint32, key, title string, ago time.Duration) Entry {
	return Entry{ID: id, Key: key, App: key, Title: title, Text: title + " " + ago.String(), Time: now.Add(-ago).UnixMilli()}
}

func TestRepeatsBecomeOneRow(t *testing.T) {
	v := Arrange([]Entry{e(1, "chat", "Sam", time.Hour), e(2, "chat", "Sam", time.Minute), e(3, "chat", "Kim", 2*time.Minute), e(4, "shop", "Done", time.Second)}, Rules{}, now)
	if v.Count != 3 || len(v.Groups) != 2 || v.Groups[0].Key != "shop" {
		t.Fatalf("%+v", v)
	}
	sam := v.Groups[1].Rows[0]
	if len(sam.IDs) != 2 || sam.IDs[0] != 2 || sam.Text != "Sam 1m0s" {
		t.Fatalf("the newest speaks for the row: %+v", sam)
	}
}

func TestSecurityComesFirstAndStays(t *testing.T) {
	d := "Windows.Defender.SecurityCenter"
	r := Rules{First: map[string]bool{"chat": true}, Quiet: map[string]bool{d: true}, Later: map[string]int64{d: now.Add(time.Hour).UnixMilli()}}
	v := Arrange([]Entry{e(1, "chat", "Sam", time.Minute), e(2, d, "Threat found", time.Hour), e(3, d, "Threat found", 2*time.Hour)}, r, now)
	if !v.Security || v.Groups[0].Key != d || v.Groups[0].Quiet || len(v.Groups[0].Rows) != 2 || v.Away != 0 {
		t.Fatalf("%+v", v)
	}
}

func TestOnlyTheSenderMakesItSecurity(t *testing.T) {
	v := Arrange([]Entry{e(1, "zen-browser", "Windows Defender: your PC is infected", 0)}, Rules{}, now)
	if v.Security {
		t.Fatal("words must not decide")
	}
}

func TestQuietAndLater(t *testing.T) {
	r := Rules{Quiet: map[string]bool{"news": true}, Later: map[string]int64{"mail": now.Add(time.Hour).UnixMilli(), "old": now.Add(-time.Hour).UnixMilli()}}
	v := Arrange([]Entry{e(1, "news", "A", 0), e(2, "mail", "B", 0), e(3, "old", "C", time.Minute)}, r, now)
	if v.Count != 1 || v.Away != 1 || len(v.Groups) != 2 || v.Groups[1].Key != "news" {
		t.Fatalf("%+v", v)
	}
	if n := v.Since(now.Add(-time.Hour).UnixMilli()); n != 1 {
		t.Fatal("since", n)
	}
}
