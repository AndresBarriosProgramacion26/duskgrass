package holder

import "testing"

func TestWords(t *testing.T) {
	for _, c := range []struct {
		programs []string
		want     string
	}{
		{nil, "It could not be done."},
		{[]string{" "}, "It could not be done."},
		{[]string{"Notes", "Notes"}, "It could not be done. Notes has it open"},
		{[]string{"Paint", "Notes"}, "It could not be done. Notes and Paint have it open"},
		{[]string{"D", "C", "B", "A"}, "It could not be done. A, B, C and others have it open"},
	} {
		if got := Words("It could not be done.", c.programs); got != c.want {
			t.Errorf("%q: %q", c.programs, got)
		}
	}
}
