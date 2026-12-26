package main

import (
	"os"
	"strings"
	"testing"

	"field/protect"
)

// The whole way of turning protection on and putting it back, with a made-up Windows.
func TestProtectionTurnsOnAndGoesBack(t *testing.T) {
	now := protect.State{Mode: "Normal"}
	var scripts []string
	wasRead, wasRun, wasApart := protection, protectRun, apart
	apart = "-protect"
	os.Remove(protectFile())
	t.Cleanup(func() { os.Remove(protectFile()); protection, protectRun, apart = wasRead, wasRun, wasApart })
	protection = func() (protect.State, error) { return now, nil }
	protectRun = func(s string) error {
		scripts = append(scripts, s)
		if strings.Contains(s, "PUAProtection 1") { // Windows takes this one and quietly leaves the rest
			now.PUAProtection = 1
		}
		if strings.Contains(s, "PUAProtection 0") {
			now.PUAProtection = 0
		}
		return nil
	}
	if _, _, err := protectBackPlan(nil, ""); err == nil {
		t.Error("offered to put back what it never turned on")
	}
	q, run, err := protectPlan(nil, "")
	if err != nil || len(q.Lines) != len(protect.List)+1 {
		t.Fatal(err, q.Lines)
	}
	if len(scripts) > 0 {
		t.Fatal("changed before the yes")
	}
	if err := run(); err == nil || !strings.Contains(err.Error(), "did not take") {
		t.Fatal("what Windows did not take was not said: ", err)
	}
	q, run, err = protectBackPlan(nil, "")
	if err != nil || !q.Grave || len(q.Lines) != 2 {
		t.Fatal(err, q.Lines)
	}
	if err := run(); err != nil || now.PUAProtection != 0 {
		t.Fatal(err, now.PUAProtection)
	}
}
