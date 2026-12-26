package after

import "testing"

func TestPlace(t *testing.T) {
	for said, want := range map[string]string{
		"and put it in Business": "Business", ", then move it to my Study files": "Study", "put in the Shop designs folder": "Shop designs", "and then file it under Personal.": "Personal",
		"and turn it into mp3": "", "to mp3": "", "put it in a pdf": "", "save it as png": "", "make smaller": "", "": "", "and move it to mp3": "",
	} {
		if got := Place(Words(said)); got != want {
			t.Errorf("%q: %q, want %q", said, got, want)
		}
	}
	if got := Words("and then to mp3"); got != "to mp3" {
		t.Error(got)
	}
}
