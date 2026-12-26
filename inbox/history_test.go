package inbox

import (
	"testing"
	"time"
)

func TestHistory(t *testing.T) {
	five := []Entry{e(1, "chat", "A", 0), e(2, "chat", "B", 0), e(3, "mail", "C", 0), e(4, "mail", "D", 0), e(5, "shop", "E", 0)}
	h := History{}
	if h.See(five, nil, now) || len(h.Lines) != 0 {
		t.Fatal("off keeps nothing", h.Lines)
	}
	h.On, h.Off = true, map[string]string{"shop": "Shop"}
	if !h.See(five, five[4:], now) || len(h.Lines) != 4 {
		t.Fatal("what left the list is kept", h.Lines)
	}
	h.See(five[4:], nil, now)
	if len(h.Lines) != 4 {
		t.Fatal("a sender switched off is not kept", h.Lines)
	}
	if h.Prune(now.Add(Keep-time.Minute)) || !h.Prune(now.Add(Keep)) || len(h.Lines) != 0 {
		t.Fatal("seven days", h.Lines)
	}
}
