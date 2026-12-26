package headless

import (
	"slices"
	"testing"
)

// TestOnlyWhatWasLookedAtRunsAtOnce holds every ability that runs without a yes, for the box and for any AI. None
// deletes, sends, buys, installs or changes security. Add one here only when that is true of it, else it asks.
func TestOnlyWhatWasLookedAtRunsAtOnce(t *testing.T) {
	atOnce := []string{"music-play", "music-pause", "music-next", "music-previous", "music-stop", "ollama-free", "vps-connect"}
	l, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range l {
		for _, a := range p.Abilities {
			if id := p.ID + "-" + a.ID; a.Level == "runs" && !slices.Contains(atOnce, id) {
				t.Errorf("%q runs without a yes and was not looked at", id)
			}
		}
	}
	// these change what can reach this PC
	for _, id := range []string{"connect", "disconnect"} {
		for _, p := range l {
			if p.ID != "tailscale" {
				continue
			}
			if a, ok := p.Ability(id); !ok || a.Level != "asks" {
				t.Errorf("tailscale-%s does not ask", id)
			}
		}
	}
}
