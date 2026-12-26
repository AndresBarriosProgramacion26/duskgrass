// Asks the real sites about well-known things the matching rules were not tuned on, and counts wrong answers.
// The expected values were written down before the first run. go run ./test/detailscheck [folder]
package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"field/details"
)

func game(id, year, developer string) details.Item {
	return details.Item{Key: "game " + id + "|year=" + year + "|developer=" + developer, Kind: "game", Have: map[string]string{"steam": id}}
}

func by(kind, want string, have ...string) details.Item {
	m := map[string]string{}
	for i := 0; i < len(have); i += 2 {
		m[have[i]] = have[i+1]
	}
	return details.Item{Key: kind + " " + strings.Join(have, " ") + "|" + want, Kind: kind, Have: m}
}

var held = []details.Item{
	game("400", "2007", "Valve"), game("620", "2011", "Valve"), game("105600", "2011", "Re-Logic"), game("413150", "2016", "ConcernedApe"),
	game("367520", "2017", "Team Cherry"), game("1145360", "2020", "Supergiant"), game("292030", "2015", "CD Projekt"), game("504230", "2018", ""),
	game("268910", "2017", "MDHR"), game("646570", "2019", "Mega Crit"), game("892970", "2021", "Iron Gate"), game("1245620", "2022", "FromSoftware"),
	by("music", "year=1997", "artist", "Radiohead", "album", "OK Computer"),
	by("music", "year=1969", "artist", "The Beatles", "album", "Abbey Road"),
	by("music", "year=1973", "artist", "Pink Floyd", "album", "The Dark Side of the Moon"),
	by("music", "year=1991", "artist", "Nirvana", "album", "Nevermind"),
	by("music", "year=2013", "artist", "Daft Punk", "album", "Random Access Memories"),
	by("music", "year=1998", "artist", "Massive Attack", "album", "Mezzanine"),
	by("music", "year=1994", "artist", "Portishead", "album", "Dummy"),
	by("music", "year=1982", "artist", "Michael Jackson", "album", "Thriller"),
	by("music", "year=", "artist", "Weezer", "album", "Weezer"), // several albums of one name: nothing is right
	by("music", "year=", "artist", "Peter Gabriel", "album", "Peter Gabriel"),
	by("book", "author=Tolkien|year=", "isbn", "9780261103573"),
	by("book", "author=Orwell|year=", "isbn", "9780451524935"),
	// by title and author no year is given: Open Library gave The Great Gatsby as 1920
	by("book", "year=", "title", "Dune", "author", "Frank Herbert"),
	by("book", "year=", "title", "Neuromancer", "author", "William Gibson"),
	by("book", "year=", "title", "Brave New World", "author", "Aldous Huxley"),
	by("book", "year=", "title", "Fahrenheit 451", "author", "Ray Bradbury"),
	// added after the first run had changed two rules (duplicate book records, the anime film kind): these measure them
	by("book", "year=", "title", "The Left Hand of Darkness", "author", "Ursula K. Le Guin"),
	by("book", "year=", "title", "The Great Gatsby", "author", "F. Scott Fitzgerald"),
	by("book", "year=", "title", "Beloved", "author", "Toni Morrison"),
	by("book", "year=", "title", "Frankenstein", "author", "Mary Shelley"),
	by("film", "director=Otomo", "title", "Akira", "year", "1988"),
	by("film", "director=Shinkai", "title", "Your Name", "year", "2016"),
	by("film", "director=Ridley Scott", "title", "Blade Runner", "year", "1982"),
	by("film", "director=Miyazaki", "title", "Spirited Away", "year", "2001"),
	by("film", "director=Nolan", "title", "Inception", "year", "2010"),
	by("film", "director=Michael Mann", "title", "Heat", "year", "1995"),
	by("film", "director=Bong", "title", "Parasite", "year", "2019"),
	by("show", "year=2008", "title", "Breaking Bad"),
	by("show", "creator=Mazin", "title", "Chernobyl", "year", "2019"),
	by("show", "year=", "title", "The Office"), // more than one: nothing is right
	by("device", "maker=NVIDIA|name=GA102", "vendor", "10de", "device", "2204"),
	by("device", "maker=Intel|name=82574L", "vendor", "8086", "device", "10d3"),
}

func main() {
	// a folder given as the first argument keeps the answers, so that a second run asks only for what a busy site left
	dir := ""
	if len(os.Args) > 1 {
		dir = os.Args[1]
	} else {
		dir, _ = os.MkdirTemp("", "details")
		defer os.RemoveAll(dir)
	}
	s := &details.Service{Dir: dir, On: func() bool { return true }, Agent: "Duskgrass/check (lookup test of a desktop program)"}
	a := s.Get(held)
	for end := time.Now().Add(4 * time.Minute); time.Now().Before(end); {
		time.Sleep(2 * time.Second)
		if a = s.Get(held); a.Waiting == 0 {
			break
		}
	}
	right, wrong, blank := 0, 0, 0
	for _, it := range held {
		_, wants, _ := strings.Cut(it.Key, "|")
		for _, w := range strings.Split(wants, "|") {
			name, want, _ := strings.Cut(w, "=")
			got := a.Found[it.Key].Fields[name].Value
			switch {
			case got == "" && want == "":
				continue // nothing to say, or nothing expected
			case got == "":
				blank++
				fmt.Println("blank", it.Key, name)
			case want == "" && (it.Kind == "music" || it.Kind == "show"):
				wrong++
				fmt.Println("WRONG", it.Key, name, "=", got, "(nothing was right)")
			case want == "":
				continue
			case strings.Contains(strings.ToLower(got), strings.ToLower(want)):
				right++
			default:
				wrong++
				fmt.Println("WRONG", it.Key, name, "=", got)
			}
		}
	}
	fmt.Printf("right %d, wrong %d, blank %d, still waiting %d\n", right, wrong, blank, a.Waiting)
}
