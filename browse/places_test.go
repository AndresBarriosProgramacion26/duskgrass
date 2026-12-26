package browse

import (
	"path/filepath"
	"testing"
	"time"
)

func TestPlacesForTheBox(t *testing.T) {
	dir := t.TempDir()
	tabs, favourites, history := filepath.Join(dir, "tabs.json"), filepath.Join(dir, "favourites.json"), filepath.Join(dir, "history.json")
	if l := Places(tabs, favourites, history); len(l) != 0 {
		t.Fatal(l)
	}
	h := OpenHistory(history)
	h.Add("https://seeds.example/", "Seeds", time.Now())
	h.Add("https://github.com/", "GitHub", time.Now())
	OpenFavourites(favourites).Toggle("https://github.com/", "GitHub")
	save(tabs, savedTabs{Tabs: []*tab{{URL: "https://open.example/", Title: "Open one"}, {}}})
	got := Places(tabs, favourites, history)
	want := []Place{{"Open one", "https://open.example/", "Open tab"}, {"GitHub", "https://github.com/", "Favourite"}, {"Seeds", "https://seeds.example/", "Visited"}}
	if len(got) != len(want) {
		t.Fatal(got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Error(got[i], "want", want[i])
		}
	}
	in := OpenInside(filepath.Join(dir, "inside.json"))
	if in.Off {
		t.Error("it starts on")
	}
	in.toggle()
	if !OpenInside(filepath.Join(dir, "inside.json")).Off {
		t.Error("the switch was not kept")
	}
}
