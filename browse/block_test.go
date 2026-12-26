//go:build linux || darwin

package browse

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestAdsAreNotFetched(t *testing.T) {
	dir := t.TempDir()
	var mu sync.Mutex
	got := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		mu.Lock()
		got[host+r.URL.Path]++
		mu.Unlock()
		w.Header().Set("Content-Type", "text/html")
		if r.URL.Path == "/" {
			fmt.Fprint(w, `<title>News</title>News<img src="http://ad.doubleclick.net/pixel"><script src="http://pagead2.googlesyndication.com/pagead/js/adsbygoogle.js"></script><img src="http://pictures.example/photo">`)
		}
	}))
	defer srv.Close()
	// every name leads to the test's own server, on the usual port as far as the page can tell
	e := start(t, "--host-resolver-rules=MAP * "+srv.Listener.Addr().String())
	address := "http://news.example/"

	b := NewBrowser(e, OpenHistory(filepath.Join(dir, "history.json")), filepath.Join(dir, "tabs.json"))
	b.Blocks = OpenBlocking(filepath.Join(dir, "blocking.json"))
	b.Start()
	ads := func() (n, pictures int) {
		mu.Lock()
		defer mu.Unlock()
		defer clear(got)
		for k, v := range got {
			if strings.Contains(k, "doubleclick") || strings.Contains(k, "syndication") {
				n += v
			}
		}
		return n, got["pictures.example/photo"]
	}
	load := func() (int, int) {
		b.Do(Command{Do: "go", Text: address})
		until(t, b, "news", titled("News"))
		time.Sleep(time.Second)
		return ads()
	}
	if n, pictures := load(); n != 0 || pictures == 0 {
		t.Error("blocking on:", n, "ads fetched,", pictures, "pictures")
	}
	b.Do(Command{Do: "block"})
	time.Sleep(300 * time.Millisecond)
	if n, _ := load(); n == 0 {
		t.Error("blocking off and still no ads")
	}
	if OpenBlocking(filepath.Join(dir, "blocking.json")).Off != true || b.State().Blocking {
		t.Error("the switch was not kept")
	}
}
