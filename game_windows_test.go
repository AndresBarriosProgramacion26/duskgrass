package main

import "testing"

func TestGameNamed(t *testing.T) {
	all := []Game{{ID: "1", Name: "Example Quest"}, {ID: "2", Name: "Example Quest 2"}, {ID: "3", Name: "Far Field 2"}}
	for name, want := range map[string]string{"far field": "3", "Far Field 2": "3", "example quest": "1", "1": "1", "quest": "", "far": "", "": ""} {
		g, _ := gameNamed(all, name)
		if g.ID != want {
			t.Errorf("%q gave %q, not %q", name, g.ID, want)
		}
	}
}
