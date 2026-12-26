//go:build windows

package main

import "testing"

// What the phases and the list look at can be asked without harm, and a wrong id is refused.
func TestPhaseAndFaultsLook(t *testing.T) {
	was := apart
	apart = "-test" // nothing is written down
	defer func() { apart = was }()
	micInUse()
	lookPhase()
	phaseNow()
	waitsFor()
	h := &hub{subs: map[*sub]bool{}, last: map[string][]byte{}}
	h.lookBroken()
	if h.setAside("later nothing-by-this-name") == nil || h.setAside("never x") == nil {
		t.Fatal("it took an id that is not on the list")
	}
}
