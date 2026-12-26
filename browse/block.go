package browse

/* Ads and trackers are not fetched: the engine is given the hosts that serve them and refuses those. The list travels
   inside Duskgrass, so nothing is downloaded and nobody is told what is open. One switch in the menu turns it off.
   The engine applies this to a page and not to a frame from another site, so an ad written straight into such a frame
   still shows; most are put there by scripts that are refused. */

import (
	_ "embed"
	"strings"
	"sync"
)

//go:embed adhosts.txt
var adHosts string

var blockPatterns = sync.OnceValue(func() []string {
	var l []string
	for _, line := range strings.Split(adHosts, "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			l = append(l, "*://"+line+"/*")
		}
	}
	return l
})

// Blocking is whether ads and trackers are blocked, kept in one file. It starts on.
type Blocking struct {
	file string
	Off  bool `json:"off"`
}

func OpenBlocking(file string) *Blocking {
	b := &Blocking{file: file}
	load(file, b)
	return b
}

func (b *Blocking) toggle() {
	b.Off = !b.Off
	save(b.file, b)
}

// commands are what tells a view what to refuse.
func (b *Blocking) commands() []devtools {
	hosts := []string{}
	if !b.Off {
		hosts = blockPatterns()
	}
	return []devtools{
		{"Network.enable", map[string]any{"maxTotalBufferSize": 0, "maxResourceBufferSize": 0}},
		{"Network.setBlockedURLs", map[string]any{"urls": hosts}},
	}
}

type devtools struct {
	method string
	params any
}

// Inside is whether Duskgrass's own searches and links open in this browser, kept in one file. It starts on.
type Inside struct {
	file string
	Off  bool `json:"off"`
}

func OpenInside(file string) *Inside {
	i := &Inside{file: file}
	load(file, i)
	return i
}

func (i *Inside) toggle() {
	i.Off = !i.Off
	save(i.file, i)
}
