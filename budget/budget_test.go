package budget

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const example = `{"budgets":{"timezone":"Asia/Colombo","total":{"unit":"usd","period":"month","limit":10},"providers":{"claude":{"unit":"plan_percent","period":"provider_reset","limit":100},"local":{"unit":"none"},"paid":{"unit":"usd","period":"month","limit":2}},"warn_at_percent":80,"at_limit":"ask"}}`

func book(t *testing.T, settings string) Book {
	d := t.TempDir()
	if settings != "" {
		os.WriteFile(filepath.Join(d, "ai.json"), []byte(settings), 0o600)
	}
	return Book{d}
}

func plan(share string, status string, resets int64) []byte {
	return []byte(fmt.Sprintf(`{"type":"rate_limit_event","rate_limit_info":{"status":%q,"rateLimitType":"five_hour",%s"resetsAt":%d}}`, status, share, resets))
}

func TestAPlan(t *testing.T) {
	b, now := book(t, example), time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	check := func(at time.Time) State {
		s, err := b.Check("claude", at)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if s := check(now); s.Known || s.Full || s.Ask {
		t.Fatal("unknown use must carry on, and not be nothing", s)
	}
	later := now.Add(time.Hour).Unix()
	b.Heard("claude", plan(`"utilization":0.83,`, "allowed_warning", later), now)
	if s := check(now); !s.Known || s.Full || s.Percent < 82 || len(b.Warnings(now)) != 1 {
		t.Fatal(s)
	}
	b.Heard("claude", plan("", "allowed", later), now)
	if s := check(now); s.Percent < 82 {
		t.Fatal("no news wiped what was known", s)
	}
	b.Heard("claude", plan(`"utilization":1,`, "allowed_warning", later), now)
	if !check(now).Full {
		t.Fatal("full")
	}
	if s := check(now.Add(2 * time.Hour)); s.Full || s.Known {
		t.Fatal("a window that is over still counts", s)
	}
	b.Heard("claude", plan("", "rejected", later), now)
	if !check(now).Full {
		t.Fatal("refused by the provider")
	}
}

func TestPaidByUse(t *testing.T) {
	b, now := book(t, example), time.Date(2026, 12, 31, 19, 0, 0, 0, time.UTC) // already January in Colombo
	b.Heard("paid", []byte(`{"type":"result","total_cost_usd":1.7,"usage":{"input_tokens":10,"output_tokens":5}}`), now)
	s, _ := b.Check("paid", now)
	if s.Full || s.Percent < 84 || s.Period != "2027-01" || len(b.Warnings(now)) != 1 {
		t.Fatal(s)
	}
	b.Unsaid("paid", now)
	if s, _ := b.Check("paid", now); !s.Ask || s.Known {
		t.Fatal(s)
	}
	b.Heard("paid", []byte(`{"type":"result","total_cost_usd":0.3}`), now)
	if s, _ := b.Check("paid", now); !s.Full {
		t.Fatal(s)
	}
	zero := book(t, `{"budgets":{"total":{"unit":"usd","limit":0},"providers":{"paid":{"unit":"usd","limit":5}}}}`)
	if s, _ := zero.Check("paid", now); !s.Full {
		t.Fatal("a total of nothing blocks")
	}
}

func TestNoBudgetsAndBadOnes(t *testing.T) {
	now := time.Now()
	if s, err := book(t, "").Check("claude", now); err != nil || s.Limited {
		t.Fatal(s, err)
	}
	if _, err := book(t, `{"budgets":{"providers":{"claude":{"unit":"euros"}}}}`).Check("claude", now); err == nil {
		t.Fatal("taken")
	}
	b := book(t, example)
	os.WriteFile(filepath.Join(b.Dir, "ai-use.json"), []byte("{"), 0o600)
	if s, _ := b.Check("paid", now); !s.Ask {
		t.Fatal("damaged use is unknown", s)
	}
}
