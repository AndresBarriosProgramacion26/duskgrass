package local

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"field/chain"
)

var schema = json.RawMessage(`{"type":"object","properties":{"say":{"type":"string"}},"required":["say"]}`)

// pretend answers as a model program would and keeps what it was sent.
func pretend(t *testing.T, tags, said string, heard *[]string) string {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		json.NewDecoder(r.Body).Decode(&b)
		j, _ := json.Marshal(b)
		*heard = append(*heard, r.URL.Path+" "+string(j))
		c, _ := json.Marshal(said)
		switch r.URL.Path {
		case "/api/tags", "/v1/models":
			w.Write([]byte(tags))
		case "/api/chat":
			w.Write([]byte(`{"message":{"content":` + string(c) + `}}`))
		case "/v1/chat/completions":
			w.Write([]byte(`{"choices":[{"message":{"content":` + string(c) + `}}]}`))
		}
	}))
	t.Cleanup(s.Close)
	return s.URL
}

func TestOllamaNeverPicksACloudModel(t *testing.T) {
	var heard []string
	at := pretend(t, `{"models":[{"name":"big:cloud","size":100},{"name":"far","size":200,"remote_host":"https://x"},
		{"name":"gpt:120b-cloud","size":300},{"name":"nomic-embed","size":400},{"name":"here","size":50}]}`, `{"say":"hi"}`, &heard)
	a, err := Find(context.Background(), Own{Address: at})
	if err != nil || a.Model != "here" {
		t.Fatal(a, err)
	}
	for _, m := range []string{"big:cloud", "far", "gpt:120b-cloud"} {
		if _, err := Find(context.Background(), Own{Address: at, Model: m}); !errors.Is(err, errAway) {
			t.Fatal(m, err)
		}
	}
	said, err := a.Chat(context.Background(), "rules", "louder", schema, 4096, chain.Turn{Asked: "play", Said: "ok"})
	if err != nil || said != `{"say":"hi"}` || !strings.Contains(heard[len(heard)-1], `"num_ctx":4096`) || !strings.Contains(heard[len(heard)-1], `"play"`) {
		t.Fatal(said, err, heard)
	}
}

func TestPrefersTheTextOnlyCopy(t *testing.T) {
	var heard []string
	for tags, want := range map[string]string{
		`{"models":[{"name":"qwen3.5:9b","size":6},{"name":"qwen3.5:9b-text","size":5}]}`: TextOnly,
		`{"models":[{"name":"qwen3.5:9b-text","size":5},{"name":"qwen3.5:9b","size":6}]}`: TextOnly,
		`{"models":[{"name":"qwen3.5:9b","size":6},{"name":"other","size":7}]}`:           "qwen3.5:9b",
	} {
		a, err := Find(context.Background(), Own{Address: pretend(t, tags, "", &heard)})
		if err != nil || a.Model != want {
			t.Fatal(tags, a, err)
		}
	}
}

func TestPicturesGoToTheWholeModel(t *testing.T) {
	text := &AI{Model: TextOnly}
	if got := text.WithPictures(); got.Model != "qwen3.5:9b" || text.Model != TextOnly {
		t.Fatal(got.Model, text.Model)
	}
	if other := (&AI{Model: "other"}); other.WithPictures() != other {
		t.Fatal("another model changed")
	}
}

func TestOtherPrograms(t *testing.T) {
	var heard []string
	at := pretend(t, `{"data":[{"id":"text-embed"},{"id":"llama"}]}`, `{"say":"hi"}`, &heard)
	a, err := Find(context.Background(), Own{Kind: "openai", Address: at + "/"})
	if err != nil || a.Model != "llama" {
		t.Fatal(a, err)
	}
	if said, err := a.Chat(context.Background(), "rules", "hi", schema, 0); err != nil || said != `{"say":"hi"}` || !strings.Contains(heard[len(heard)-1], "json_schema") {
		t.Fatal(said, err, heard)
	}
	for _, wrong := range []string{`hello`, `{"say":1}`, `{}`} {
		b, err := Find(context.Background(), Own{Kind: "openai", Address: pretend(t, `{"data":[{"id":"m"}]}`, wrong, &heard)})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := b.Chat(context.Background(), "rules", "hi", schema, 0); !errors.Is(err, errRead) {
			t.Fatal(wrong, err)
		}
	}
}

func TestOnlyThisPC(t *testing.T) {
	for _, at := range []string{"http://192.168.1.5:11434", "https://api.example.com", "http://example.com", "http://127.0.0.1.example.com", "http://u@127.0.0.1", "ftp://127.0.0.1"} {
		if _, err := Find(context.Background(), Own{Address: at}); !errors.Is(err, errAway) {
			t.Error(at, err)
		}
	}
	away := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.com/api/tags", http.StatusFound)
	}))
	defer away.Close()
	if _, err := Find(context.Background(), Own{Address: away.URL}); err == nil {
		t.Error("followed a redirect")
	}
	if _, err := here().Get("http://192.0.2.1/"); !errors.Is(err, errAway) {
		t.Error("left this PC:", err)
	}
}

// Rest unloads what was used and is still loaded, and nothing else.
func TestRest(t *testing.T) {
	var unloaded []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/chat":
			w.Write([]byte(`{"message":{"content":"{}"}}`))
		case "/api/ps":
			w.Write([]byte(`{"models":[{"name":"mine:1"},{"name":"theirs:1"}]}`))
		case "/api/generate":
			b, _ := io.ReadAll(r.Body)
			unloaded = append(unloaded, string(b))
			w.Write([]byte(`{}`))
		}
	}))
	defer s.Close()
	clear(used.at)
	a := &AI{Model: "mine:1", base: s.URL, web: here()}
	if _, err := a.Chat(context.Background(), "s", "u", []byte(`{}`), 100); err != nil {
		t.Fatal(err)
	}
	Rest(context.Background())
	Rest(context.Background())
	if len(unloaded) != 1 || unloaded[0] != `{"keep_alive":0,"model":"mine:1"}` {
		t.Fatal(unloaded)
	}
}

func TestAModelThatCanNotUseToolsSaysSo(t *testing.T) {
	said := `{"capabilities":["completion"]}`
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, said) }))
	defer s.Close()
	a := &AI{Model: "example", base: s.URL, web: here()}
	for answer, want := range map[string]bool{said: false, `{"capabilities":["completion","tools"]}`: true, `{}`: true} {
		said = answer
		if a.Tools(context.Background()) != want {
			t.Error(answer)
		}
	}
}

// Calls that differ in these would load the model again, and the one loaded ahead would be wasted.
func TestEveryCallLoadsTheSameWay(t *testing.T) {
	var heard []string
	a := &AI{Model: "example", web: here(), base: pretend(t, "", `{"say":"hi"}`, &heard)}
	a.Load(context.Background())
	a.Chat(context.Background(), "rules", "one", schema, 6144)
	a.Draw(context.Background(), "rules", "two", schema, 6144, 900, func(string) {})
	for _, body := range heard {
		if !strings.Contains(body, `"num_batch":128`) || !strings.Contains(body, `"num_ctx":6144`) {
			t.Error(body)
		}
	}
	if len(heard) != 3 {
		t.Fatal(heard)
	}
}
