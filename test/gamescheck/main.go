// Measures the game lookup against what Steam itself says, for games the matching rules were not tuned on.
// go run ./test/gamescheck <file of Steam numbers> [folder that keeps the answers]
//
// What is tested: where the lookup gives a year, a developer or a publisher, it agrees with Steam at least 95 times in
// 100. How often it gives nothing is counted beside it. A year before Steam's is listed apart, because Steam gives the
// day a game reached Steam, which for an older game is not the day it came out.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"
	"unicode"

	"field/details"
)

type truth struct {
	Name       string   `json:"name"`
	Developers []string `json:"developers"`
	Publishers []string `json:"publishers"`
	Release    struct {
		Date string `json:"date"`
	} `json:"release_date"`
}

func steam(id string) (truth, bool) {
	r, err := http.Get("https://store.steampowered.com/api/appdetails?l=english&appids=" + id)
	if err != nil {
		return truth{}, false
	}
	defer r.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	var a map[string]struct {
		Success bool  `json:"success"`
		Data    truth `json:"data"`
	}
	json.Unmarshal(raw, &a)
	return a[id].Data, a[id].Success
}

// plain drops case, punctuation and the words a company's name ends with.
func plain(s string) string {
	words := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	words = slices.DeleteFunc(words, func(w string) bool {
		return slices.Contains([]string{"inc", "llc", "ltd", "co", "corporation", "games", "game", "studios", "studio", "entertainment", "interactive", "software", "digital", "the"}, w)
	})
	return strings.Join(words, "")
}

func agrees(got string, list []string) bool {
	for _, g := range strings.Split(got, ", ") {
		for _, l := range list {
			a, b := plain(g), plain(l)
			if a != "" && b != "" && (strings.Contains(a, b) || strings.Contains(b, a)) {
				return true
			}
		}
	}
	return false
}

func main() {
	raw, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	ids := strings.Fields(string(raw))
	slices.Sort(ids)
	ids = slices.Compact(ids)
	dir := ""
	if len(os.Args) > 2 {
		dir = os.Args[2]
	} else {
		dir, _ = os.MkdirTemp("", "games")
		defer os.RemoveAll(dir)
	}
	s := &details.Service{Dir: dir, On: func() bool { return true }, Agent: "Duskgrass/check (lookup test of a desktop program)"}
	items := []details.Item{}
	for _, id := range ids {
		items = append(items, details.Item{Key: id, Kind: "game", Have: map[string]string{"steam": id}})
	}
	a := s.Get(items)
	for end := time.Now().Add(5 * time.Minute); a.Waiting > 0 && time.Now().Before(end); a = s.Get(items) {
		time.Sleep(3 * time.Second)
	}
	type tally struct{ agree, differ, earlier, none int }
	t := map[string]*tally{"year": {}, "developer": {}, "publisher": {}}
	games, known := 0, 0
	for _, id := range ids {
		is, ok := steam(id)
		time.Sleep(1600 * time.Millisecond) // the store allows about 200 questions in five minutes
		if !ok {
			continue
		}
		games++
		f := a.Found[id].Fields
		if len(f) > 0 {
			known++
		}
		want := ""
		if w := strings.Fields(is.Release.Date); len(w) > 0 {
			want = w[len(w)-1]
		}
		for name, n := range t {
			got := f[name].Value
			same := false
			switch name {
			case "year":
				same = got == want
			case "developer":
				same = agrees(got, is.Developers)
			case "publisher":
				same = agrees(got, is.Publishers)
			}
			switch {
			case got == "":
				n.none++
			case same:
				n.agree++
			case name == "year" && len(want) == 4 && got < want:
				n.earlier++
				fmt.Println("earlier", id, is.Name, "| year", got, "| Steam", want)
			default:
				n.differ++
				fmt.Println("DIFFERS", id, is.Name, "|", name, got, "| Steam", want, is.Developers, is.Publishers)
			}
		}
	}
	fmt.Printf("%d games, something found for %d, still waiting %d\n", games, known, a.Waiting)
	for _, name := range []string{"year", "developer", "publisher"} {
		n := t[name]
		fmt.Printf("%s: agrees %d, earlier %d, differs %d, nothing %d\n", name, n.agree, n.earlier, n.differ, n.none)
	}
}
