package blocks

import (
	"bufio"
	"context"
	"os"
	"strings"
	"testing"

	"field/local"
	"field/router"
)

func TestWanted(t *testing.T) {
	if !Wanted(`{"want":"panel"}`) || Wanted(`{"want":"command"}`) || Wanted(`panel`) || Wanted(``) {
		t.Fatal("only a plain yes draws")
	}
	for _, q := range []string{"a volume Slider please", "a dial for how bright the screen is", "I want a slider for the screen brightness"} {
		if !Named(q) {
			t.Error("not drawn without a model:", q)
		}
	}
	for _, q := range []string{"dial my brother", "the dial on my watch is loose", "turn off the slider in the network settings", "why is my volume slider stuck", "a dialogue about sound"} {
		if Named(q) {
			t.Error("drawn without a model:", q)
		}
	}
}

// TestRealWants counts how often a model on this PC tells a request for a panel from the rest, by the same code the ask
// box uses. testdata/wants.txt is what the rules were worded on. testdata/wants-held.txt was written before them and
// never used to change them; if it is, write a new one. Run as TestRealModel is, with -run RealWants.
func TestRealWants(t *testing.T) {
	model := os.Getenv("BLOCKS_MODEL")
	if model == "" {
		t.Skip("set BLOCKS_MODEL to run")
	}
	a, err := local.Find(context.Background(), local.Own{Model: model})
	if err != nil {
		t.Fatal(err)
	}
	names := router.Names{Modes: []string{"Work", "Business", "Game", "Relax"}, Apps: []string{"Zen", "Discord", "Terminal"}, Games: []string{"Path of Exile", "Counter-Strike 2"}}
	for _, name := range []string{"testdata/wants.txt", "testdata/wants-held.txt"} {
		f, err := os.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		var panels, drawn, others, left int
		for l := bufio.NewScanner(f); l.Scan(); {
			want, q, ok := strings.Cut(l.Text(), "|")
			if !ok {
				continue
			}
			// as in the box: a plain command is done by its rule and no model is asked
			action, _, plain := router.Fixed(q, names)
			plain = plain && router.Plain(action)
			got := !plain && Named(q)
			if !plain && !got {
				said, err := a.Chat(context.Background(), WantsRules, q, WantsSchema, 6144)
				if err != nil {
					t.Fatal(err)
				}
				got = Wanted(said)
			}
			if want == "y" {
				panels++
				if got {
					drawn++
				}
			} else {
				others++
				if !got {
					left++
				}
			}
			if got != (want == "y") {
				t.Logf("missed, panel=%v: %s", got, q)
			}
		}
		t.Logf("%s: %d of %d drawn, %d of %d left alone", name, drawn, panels, left, others)
		// a panel where something should have been done is the worse mistake
		if drawn*100 < panels*80 || left*100 < others*95 {
			t.Errorf("%s is under the pass mark of 80 in 100 drawn and 95 in 100 left alone", name)
		}
	}
}
