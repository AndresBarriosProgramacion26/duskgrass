package shop

import "testing"

func TestGameState(t *testing.T) {
	for flags, want := range map[uint64]string{4: "", 0: "", 6: "An update is waiting in Steam", 1026: "An update is waiting in Steam", 516: "An update is paused in Steam", 1048580: "Steam is updating it now", 68: ""} {
		if got := GameState(flags); got != want {
			t.Error(flags, got)
		}
	}
}
