package safety

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The page of changes says which of them removing Duskgrass puts back. Removal has to do each of those.
func TestRemovalPutsBackWhatThePageSays(t *testing.T) {
	read := func(name string) string {
		b, err := os.ReadFile("../" + name)
		if err != nil {
			t.Fatal(err)
		}
		return strings.ReplaceAll(string(b), "\r", "")
	}
	remove := regexp.MustCompile(`(?s)\nfunc removeAll\(\) .*?\n\}`).FindString(read("install.go"))
	// by the id of each change marked as put back by removal, what in removal does it. The bar and the Start key are only
	// Duskgrass's while it runs, so closing it gives them back.
	does := map[string]string{"start": `{"start", `, "bar": "closeRunning()", "startkey": "closeRunning()", "files": `{"files", `, "browser": "listBrowser(false)", "lighter:": "allBack()"}
	added := regexp.MustCompile(`(?s)add\("([a-z:]+)".{0,300}?, (true|false),`).FindAllStringSubmatch(read("putback.go"), -1)
	if len(added) < 8 {
		t.Fatal("the list was not read:", added)
	}
	for _, a := range added {
		id, removal := a[1], a[2] == "true"
		switch how, ok := does[id]; {
		case removal && !ok:
			t.Errorf("%s is said to be put back by removal, and nothing here says how", id)
		case removal && !strings.Contains(remove, how):
			t.Errorf("removal no longer does %q, which puts back %s", how, id)
		case !removal && ok:
			t.Errorf("removal puts %s back, and the page says it does not", id)
		}
	}
}
