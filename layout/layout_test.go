package layout

import (
	"maps"
	"strings"
	"testing"
)

func TestMatch(t *testing.T) {
	saved := []Window{{Exe: "a.exe", Class: "main"}, {Exe: "a.exe", Class: "tool"}, {Exe: "b.exe", Class: "x"}}
	open := []Window{{Exe: "A.exe", Class: "tool"}, {Exe: "c.exe"}, {Exe: "a.exe", Class: "other"}, {Exe: "a.exe", Class: "main"}}
	if got := Match(saved, open); !maps.Equal(got, map[int]int{0: 1, 3: 0}) {
		t.Errorf("%v", got)
	}
	if got := Match(saved[:1], open[2:3]); !maps.Equal(got, map[int]int{0: 0}) {
		t.Errorf("another kind of the same program: %v", got)
	}
	if Name("  Work   day ") != "Work day" || Name(" ") != "" || Name(strings.Repeat("x", 41)) != "" {
		t.Error("names")
	}
}
