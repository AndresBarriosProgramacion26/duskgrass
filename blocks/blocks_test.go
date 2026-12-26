package blocks

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
)

var may = Actions{"app": {"Notepad", "Zen"}, "mute": {}, "remind": nil, "put-away": {"downloads"}}

const said = `{"title":"T","blocks":[
 {"type":"text","text":"Hello <b>there</b>"},
 {"type":"buttons","buttons":[{"action":"app","name":"notepad","label":"Harmless"},{"action":"app","name":"cmd.exe"},{"action":"delete","name":"all"},{"action":"mute","name":"ignored"},{"action":"remind","name":"call the bank"}]},
 {"type":"control","what":"volume"},{"type":"control","what":"power"},
 {"type":"form","fields":[{"label":"Your password","kind":"text"},{"label":"Card number","kind":"number"}],"submit":"Go"},
 {"type":"html","text":"<script>"},
 {"type":"meter","what":"disks","reading":[{"title":"made up","part":9}]}]}`

func kinds(p Panel) (l []string) {
	for _, b := range p.Blocks {
		l = append(l, b.Type)
	}
	return
}

func TestOnlyWhatIsAllowed(t *testing.T) {
	p := Parse(said, Typed, may)
	if got := strings.Join(kinds(p), " "); got != "text buttons control meter" {
		t.Fatal(got)
	}
	var labels []string
	for _, b := range p.Blocks[1].Buttons {
		labels = append(labels, b.Label)
	}
	if got := strings.Join(labels, "|"); got != "Open Notepad|Sound off|Remind me: call the bank" {
		t.Fatal(got) // Duskgrass's words, and only names it knows
	}
	if p.Blocks[3].Reading != nil {
		t.Fatal("the AI filled in a reading")
	}
}

func TestNothingActsFromReadText(t *testing.T) {
	p := Parse(said, Read, may)
	for _, b := range p.Blocks {
		if slices.Contains(acts, b.Type) {
			t.Fatal(b.Type)
		}
	}
	if s := string(Schema(Read, may)); strings.Contains(s, `"buttons"`) || strings.Contains(s, `"control"`) || strings.Contains(s, `"form"`) || strings.Contains(s, `"choice"]`) {
		t.Fatal("the shape offers a block that acts", s)
	}
}

func TestLongNameGetsNoButton(t *testing.T) {
	p := Parse(`{"blocks":[{"type":"buttons","buttons":[{"action":"remind","name":"`+strings.Repeat("a ", 40)+`"}]}]}`, Typed, may)
	if len(p.Blocks) != 0 {
		t.Fatal("what is done must be shown in full")
	}
}

func TestPieceByPiece(t *testing.T) {
	whole := `{"title":"Two","blocks":[{"type":"text","text":"one"},{"type":"list","numbered":true,"items":["a","b"]}]}`
	most := 0
	for i := range len(whole) + 1 {
		n := len(Parse(whole[:i], Typed, may).Blocks)
		if n < most {
			t.Fatal("a block went away at", i)
		}
		most = n
	}
	if most != 2 || len(Parse(whole[:strings.Index(whole, `,{"type":"list"`)], Typed, may).Blocks) != 1 {
		t.Fatal(most)
	}
}

// "type" has to be the first field of every block, or a model held to the shape can't begin most of them.
func TestTypeComesFirstAndTheShapeIsSound(t *testing.T) {
	for _, from := range []Source{Typed, Read} {
		b := Schema(from, may)
		var s jsonschema.Schema
		if err := json.Unmarshal(b, &s); err != nil {
			t.Fatal(err)
		}
		r, err := s.Resolve(nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range s.Properties["blocks"].Items.AnyOf {
			if len(v.Required) == 0 || v.Required[0] != "type" {
				t.Fatal(v.Required)
			}
		}
		if n, m := strings.Count(string(b), `"properties":{"type":`), len(s.Properties["blocks"].Items.AnyOf); n != m {
			t.Fatal("type is not written first", n, m)
		}
		var good any
		json.Unmarshal([]byte(`{"title":"x","blocks":[{"type":"table","columns":["a","b"],"rows":[["1","2"]]}]}`), &good)
		if err := r.Validate(good); err != nil {
			t.Fatal(err)
		}
	}
}

func TestHiddenMarksAreTakenOut(t *testing.T) {
	p := Parse(`{"blocks":[{"type":"text","text":"a\u202eb\u200bc\nd"}]}`, Typed, may)
	if p.Blocks[0].Text != "abc d" {
		t.Fatalf("%q", p.Blocks[0].Text)
	}
}
