package main

import (
	"os"
	"strings"
	"testing"

	"field/netsafe"
)

// Nothing changes before the yes, a change Windows does not take is said, and it goes back.
func TestNetworkProtectionAsksAndGoesBack(t *testing.T) {
	card := "{11111111-2222-3333-4444-555555555555}"
	now := netsafe.State{Cards: []netsafe.Card{{ID: card, NetBIOS: "0"}}}
	var scripts []string
	wasRead, wasRun, wasApart := netState, protectRun, apart
	apart = "-netsafe"
	os.Remove(netFile())
	t.Cleanup(func() { os.Remove(netFile()); netState, protectRun, apart = wasRead, wasRun, wasApart })
	netState = func() (netsafe.State, error) { return now, nil }
	protectRun = func(s string) error {
		scripts = append(scripts, s)
		if strings.Contains(s, "EnableMulticast 0") {
			now.LLMNR = "0"
		}
		if strings.Contains(s, "Remove-ItemProperty") {
			now.LLMNR = ""
		}
		return nil
	}
	if _, _, err := netBackPlan(nil, ""); err == nil {
		t.Error("offered to put back what it never changed")
	}
	_, run, err := netPlan(nil, "")
	if err != nil || len(scripts) > 0 {
		t.Fatal(err, scripts)
	}
	if err := run(); err == nil || !strings.Contains(err.Error(), "did not take") {
		t.Fatal("what Windows did not take was not said: ", err)
	}
	q, run, err := netBackPlan(nil, "")
	if err != nil || !q.Grave {
		t.Fatal(err)
	}
	if err := run(); err != nil || now.LLMNR != "" {
		t.Fatal(err, now.LLMNR)
	}
}
