//go:build linux || darwin

package browse

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAPasswordBoxOnANewSiteIsPointedOut(t *testing.T) {
	e, dir := start(t), t.TempDir()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, `<title>Sign in</title><input id="name"><input id="pw" type="password" value="hunter2">
			<input id="masked" style="-webkit-text-security: disc"><div id="shadow"></div>
			<script>shadow.attachShadow({mode:'open'}).innerHTML = '<input type=password>';
			Object.defineProperty(document, 'activeElement', {get: () => null}) // a page that would rather not be looked at</script>`)
	}))
	defer srv.Close()
	port := srv.URL[strings.LastIndexByte(srv.URL, ':'):]
	b := NewBrowser(e, OpenHistory(filepath.Join(dir, "history.json")), filepath.Join(dir, "tabs.json"))
	b.Do(Command{Do: "go", Text: "http://bank.example" + port + "/"})
	until(t, b, "signing in", titled("Sign in"))

	focus := func(script string) State {
		t.Helper()
		ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, err := b.front().view.Call(ctx, "Runtime.evaluate", map[string]any{"expression": script}); err != nil {
			t.Fatal(err)
		}
		b.Refresh(time.Now())
		return b.State()
	}
	if s := focus(`document.getElementById('name').focus()`); s.SignIn != nil {
		t.Fatal("a name box needs no warning", s.SignIn)
	}
	for _, box := range []string{`document.getElementById('pw').focus()`, `document.getElementById('masked').focus()`, `document.getElementById('shadow').shadowRoot.firstChild.focus()`} {
		b.front().signIn = nil
		focus(`document.getElementById('name').focus()`)
		if s := focus(box); s.SignIn == nil || s.SignIn.Site != "bank.example"+port {
			t.Fatal(box, s.SignIn)
		}
	}
	if s := focus(`document.getElementById('name').focus()`); s.SignIn == nil {
		t.Error("the warning stays while the tab is on the site")
	}
	b.Do(Command{Do: "known", Text: "other.example"})
	if b.State().SignIn == nil {
		t.Error("only the site that is shown can be said to be known")
	}
	b.Do(Command{Do: "known", Text: "bank.example" + port})
	if s := focus(`document.getElementById('pw').focus()`); s.SignIn != nil {
		t.Error("a known site is not warned about again")
	}
	kept, _ := os.ReadFile(filepath.Join(dir, "sites.json"))
	if strings.Contains(string(kept), "hunter2") || !strings.Contains(string(kept), "bank.example") {
		t.Error("only the site is kept:", string(kept))
	}
	b.Do(Command{Do: "forget"})
	if s := focus(`document.getElementById('pw').focus()`); s.SignIn == nil {
		t.Error("clearing the history forgets the sites too")
	}
}
