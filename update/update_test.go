package update

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		have, latest string
		want         bool
	}{{"v0.1.0", "v0.2.0", true}, {"0.1.9", "v0.1.10", true}, {"v0.1.0-beta", "v0.1.0", true}, {"v0.1.0", "v0.1.0", false},
		{"v0.2.0", "v0.1.0", false}, {"v0.1.0", "v0.1.0-beta", false}, {"", "v1.0.0", false}, {"v0.1.0", "../x", false}} {
		if got := Newer(c.have, c.latest); got != c.want {
			t.Error(c.have, c.latest, got)
		}
	}
}

func TestLatest(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/a/b/releases" || r.Header.Get("User-Agent") != "Duskgrass" || r.ContentLength > 0 {
			http.Error(w, "no", 400)
			return
		}
		io.WriteString(w, `[{"tag_name":"v0.1.0"},{"tag_name":"v0.3.0","draft":true},{"tag_name":"v0.2.0-beta"},{"tag_name":"nightly"}]`)
	}))
	defer s.Close()
	got, err := Latest(context.Background(), s.Client(), s.URL, "a/b")
	if err != nil || got != "v0.2.0-beta" {
		t.Fatal(got, err)
	}
}
