package loops

import (
	"strings"
	"testing"
)

func broken() {
	var m map[string]int
	m["private words"] = 1
}

func TestABrokenLoopIsStartedAgainAFewTimes(t *testing.T) {
	ran, told := 0, []bool{}
	Restarting(func() { ran++; broken() }, 0, func(where string, again bool) {
		if !strings.HasPrefix(where, "loops_test.go:") {
			t.Fatal("broke at", where)
		}
		told = append(told, again)
	})
	if ran != Tries+1 || len(told) != ran || !told[0] || told[Tries] {
		t.Fatal(ran, told)
	}
}

func TestALoopThatRecoversOrEndsIsLeftAlone(t *testing.T) {
	ran := 0
	Restarting(func() {
		if ran++; ran == 1 {
			broken()
		}
	}, 0, func(string, bool) {})
	if ran != 2 {
		t.Fatal(ran)
	}
}

func TestNotingLetsThePanicGoOn(t *testing.T) {
	said := ""
	defer func() {
		if recover() == nil || !strings.HasPrefix(said, "loops_test.go:") {
			t.Fatal("not passed on, or not told:", said)
		}
	}()
	Noting(broken, func(where string) { said = where })
}
