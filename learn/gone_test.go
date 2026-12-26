package learn

import "testing"

func TestLearnedWordsForARemovedProgram(t *testing.T) {
	keys := []Key{{Action: "mode", Name: "Work"}, {Action: "app", Name: "Paint"}}
	if Gone(keys, nil, []string{"Paint", "Paint Shop Pro"}) {
		t.Error("it is still installed")
	}
	if !Gone(keys, nil, []string{"Paint Shop Pro"}) {
		t.Error("another program with the name in it must not be opened in its place")
	}
	if Gone(keys, []string{"Paint"}, nil) {
		t.Error("one of the person's own apps counts")
	}
}
