package browse

/* What makes the browser part of Duskgrass rather than a program beside it: the box finds its open tabs, favourites
   and history, and Duskgrass's own searches and links open in it. All of it is read from the browser's files on this
   computer. */

// Place is a page the person has been to or kept.
type Place struct {
	Title string `json:"title"`
	URL   string `json:"url"`
	Kind  string `json:"kind"` // Open tab, Favourite or Visited
}

const mostPlaces = 300

// Places are the open tabs, then the favourites, then the pages visited lately, each address once.
func Places(tabsFile, favouritesFile, historyFile string) []Place {
	var l []Place
	had := map[string]bool{}
	add := func(title, url, kind string) {
		if url != "" && !had[url] && len(l) < mostPlaces {
			had[url] = true
			l = append(l, Place{title, url, kind})
		}
	}
	var open savedTabs
	load(tabsFile, &open)
	for _, t := range open.Tabs {
		if t != nil {
			add(t.Title, plain(t.URL), "Open tab")
		}
	}
	for _, v := range OpenFavourites(favouritesFile).List() {
		add(v.Title, v.URL, "Favourite")
	}
	for _, v := range OpenHistory(historyFile).Find("", mostPlaces) {
		add(v.Title, v.URL, "Visited")
	}
	return l
}
