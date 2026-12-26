// Package local talks to an AI model that runs on this PC. Private notes go through it, so it only ever calls an address
// of this PC, follows nothing elsewhere and refuses a model that a program here would pass on to a cloud.
package local

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"syscall"

	"field/chain"

	"github.com/google/jsonschema-go/jsonschema"
)

// Own is what ai.json says of a provider. Empty means Ollama, with the model picked here.
type Own struct {
	// Kind is "ollama", or "openai" for any other program that runs models and speaks as OpenAI does: llama.cpp, LM Studio,
	// Jan, vLLM. That program has to run the model itself; whether it does can't be checked from here.
	Kind    string `json:"kind"`
	Address string `json:"address"`
	Model   string `json:"model"`
}

// TextOnly is the usual model without its picture part, as text-only.ps1 makes it. It answers typed words the same and
// takes less memory. Whatever sends a picture first asks for WithPictures.
const TextOnly = "qwen3.5:9b-text"

// WithPictures gives the model to use once there is a picture to read: for the text-only copy that is the whole model it
// was made from, and any other model is itself.
func (a *AI) WithPictures() *AI {
	if a.Model != TextOnly {
		return a
	}
	b := *a
	b.Model = strings.TrimSuffix(TextOnly, "-text")
	return &b
}

// Ollama is where Ollama answers unless it is told otherwise.
const Ollama = "http://127.0.0.1:11434"

// ErrStopped says that nothing answers there. It may only have to be started.
var ErrStopped = errors.New("The AI on this PC is not running")

var (
	errNone   = errors.New("No AI model for this is on this PC")
	errSilent = errors.New("The AI on this PC did not answer")
	errRead   = errors.New("The AI's answer could not be read")
	errAway   = errors.New("That model is not run on this PC, so it is not used")
)

// used are the Ollama models asked since the last Rest, each with the address it was asked at.
var used = struct {
	sync.Mutex
	at map[[2]string]bool
}{at: map[[2]string]bool{}}

// Rest takes the models that were used out of memory, for when a game takes the screen. Others, which something else
// loaded, are left alone, and so are programs that speak as OpenAI does, which have no way to be asked.
func Rest(ctx context.Context) {
	used.Lock()
	defer used.Unlock()
	for k := range used.at {
		a := &AI{base: k[0], web: here()}
		var loaded struct {
			Models []struct {
				Name string `json:"name"`
			} `json:"models"`
		}
		if a.send(ctx, "GET", "/api/ps", nil, &loaded) != nil {
			continue // tried again at the next look
		}
		for _, m := range loaded.Models { // asking to unload one that isn't loaded would load it first
			if m.Name == k[1] && a.send(ctx, "POST", "/api/generate", map[string]any{"model": m.Name, "keep_alive": 0}, &struct{}{}) != nil {
				return
			}
		}
		delete(used.at, k)
	}
}

// AI is one model that is there now.
type AI struct {
	Model  string
	base   string
	openai bool
	web    *http.Client
	Spent  func(Use) // hears what each answer of Chat took; may be nil
}

// Address is where the model answers, without a path.
func (a *AI) Address() string { return a.base }

// here is a web client that can't leave this PC: no proxy, no redirect, and no connection to any other address.
func here() *http.Client {
	dial := &net.Dialer{Control: func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if ip := net.ParseIP(host); err != nil || ip == nil || !ip.IsLoopback() {
			return errAway
		}
		return nil
	}}
	return &http.Client{
		Transport:     &http.Transport{Proxy: nil, DialContext: dial.DialContext, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// passedOn says whether Ollama would send this model's work to a cloud.
func passedOn(name, model, host string) bool {
	return model != "" || host != "" || strings.HasSuffix(name, ":cloud") || strings.HasSuffix(name, "-cloud")
}

// Find gives the model to use now.
func Find(ctx context.Context, own Own) (*AI, error) {
	a := &AI{base: strings.TrimRight(own.Address, "/"), openai: own.Kind == "openai", web: here()}
	if a.base == "" {
		if a.openai {
			return nil, ErrStopped
		}
		a.base = Ollama
	}
	u, err := url.Parse(a.base)
	if err != nil || u.Scheme != "http" || u.User != nil {
		return nil, errAway
	}
	if ip := net.ParseIP(u.Hostname()); u.Hostname() != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return nil, errAway
	}
	if a.openai {
		var l struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		if err := a.send(ctx, "GET", "/v1/models", nil, &l); err != nil {
			return nil, ErrStopped
		}
		for _, m := range l.Data {
			if m.ID == own.Model || own.Model == "" && !strings.Contains(m.ID, "embed") {
				a.Model = m.ID
				return a, nil
			}
		}
		return nil, errNone
	}
	var l struct {
		Models []struct {
			Name        string `json:"name"`
			Size        int64  `json:"size"`
			RemoteModel string `json:"remote_model"`
			RemoteHost  string `json:"remote_host"`
		} `json:"models"`
	}
	if err := a.send(ctx, "GET", "/api/tags", nil, &l); err != nil {
		return nil, ErrStopped
	}
	size, usual := int64(0), ""
	for _, m := range l.Models { // the person's choice, else the usual one, else the largest that fits beside other work
		away := passedOn(m.Name, m.RemoteModel, m.RemoteHost)
		switch {
		case own.Model != "":
			if m.Name == own.Model {
				if away {
					return nil, errAway
				}
				a.Model = m.Name
				return a, nil
			}
		case away:
		case m.Name == TextOnly:
			a.Model = m.Name
			return a, nil
		case strings.HasPrefix(m.Name, "qwen3.5:9b"):
			usual = m.Name // the copy without pictures may be further down
		case !strings.Contains(m.Name, "embed") && m.Size < 8<<30 && m.Size > size:
			a.Model, size = m.Name, m.Size
		}
	}
	if usual != "" {
		a.Model = usual
	}
	if a.Model == "" {
		return nil, errNone
	}
	return a, nil
}

func (a *AI) send(ctx context.Context, method, path string, body, into any) error {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	q, err := http.NewRequestWithContext(ctx, method, a.base+path, r)
	if err != nil {
		return err
	}
	if body != nil {
		q.Header.Set("Content-Type", "application/json")
	}
	res, err := a.web.Do(q)
	if err != nil {
		return errSilent
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(into) != nil {
		return errRead
	}
	return nil
}

// Ollama gets the same two numbers with every call that loads a model: a call that differs loads it anew.
//
// batch is how much it reads at a time. Some models (qwen3.5 is one) can't go back to any point in what they have read,
// only to places saved on the way, the last of them one batch before the end. With Ollama's own batch that place is
// about a thousand tokens back, so most of the box's rules were read again for every request. With this one it is inside
// the rules' end. Measured with qwen3.5:9b without a graphics card: reading a second request fell from 55 s to 9 s.
const (
	batch = 128
	room0 = 6144 // what the box asks for, so that the model loaded ahead of it is the one it uses
)

func options(room, most int) map[string]any {
	return map[string]any{"temperature": 0, "num_ctx": room, "num_batch": batch, "num_predict": most}
}

// Load has Ollama put the model in memory now, for five minutes, without asking it anything.
func (a *AI) Load(ctx context.Context) error {
	if a.openai {
		return nil
	}
	used.Lock()
	used.at[[2]string{a.base, a.Model}] = true
	used.Unlock()
	return a.send(ctx, "POST", "/api/generate", map[string]any{"model": a.Model, "keep_alive": "5m",
		"options": map[string]any{"num_ctx": room0, "num_batch": batch}}, &struct{}{})
}

// Tools says whether this model can use tools, which a job needs. Only a program that says what its models can do, and
// leaves tools out, gets a no.
func (a *AI) Tools(ctx context.Context) bool {
	var out struct {
		Capabilities []string `json:"capabilities"`
	}
	if a.openai || a.send(ctx, "POST", "/api/show", map[string]any{"model": a.Model}, &out) != nil {
		return true
	}
	return len(out.Capabilities) == 0 || slices.Contains(out.Capabilities, "tools")
}

// Use is what an answer took, in tokens.
type Use struct{ In, Out int }

func (a *AI) spent(u Use) {
	if a.Spent != nil && u.In+u.Out > 0 {
		a.Spent(u)
	}
}

// Chat asks once and gives back the model's words, which fit the schema. room is how much text it can hold, where that
// can be set from here, and before is what was just said, if that matters.
func (a *AI) Chat(ctx context.Context, system, user string, schema json.RawMessage, room int, before ...chain.Turn) (string, error) {
	messages := []map[string]string{{"role": "system", "content": system}}
	for _, t := range before {
		messages = append(messages, map[string]string{"role": "user", "content": t.Asked}, map[string]string{"role": "assistant", "content": t.Said})
	}
	messages = append(messages, map[string]string{"role": "user", "content": user})
	if !a.openai {
		used.Lock()
		used.at[[2]string{a.base, a.Model}] = true
		used.Unlock()
		var out struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			RemoteModel string `json:"remote_model"`
			RemoteHost  string `json:"remote_host"`
			In          int    `json:"prompt_eval_count"`
			Out         int    `json:"eval_count"`
		}
		err := a.send(ctx, "POST", "/api/chat", map[string]any{"model": a.Model, "stream": false, "think": false, "keep_alive": "5m", "format": schema,
			"options":  options(room, 400),
			"messages": messages}, &out)
		a.spent(Use{out.In, out.Out})
		if err == nil && (out.RemoteModel != "" || out.RemoteHost != "") {
			err = errAway
		}
		if err == nil && fits(schema, strings.TrimSpace(out.Message.Content)) != nil { // nothing runs from an answer of another shape
			err = errRead
		}
		return out.Message.Content, err
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			In  int `json:"prompt_tokens"`
			Out int `json:"completion_tokens"`
		} `json:"usage"`
	}
	err := a.send(ctx, "POST", "/v1/chat/completions", map[string]any{"model": a.Model, "stream": false, "temperature": 0, "max_tokens": 400,
		"response_format": map[string]any{"type": "json_schema", "json_schema": map[string]any{"name": "answer", "schema": schema}},
		"messages":        messages}, &out)
	a.spent(Use{out.Usage.In, out.Usage.Out})
	if err != nil {
		return "", err
	}
	if len(out.Choices) == 0 {
		return "", errRead
	}
	said := strings.TrimSpace(out.Choices[0].Message.Content)
	if fits(schema, said) != nil { // not every program holds its model to the schema
		return "", errRead
	}
	return said, nil
}

func fits(schema json.RawMessage, said string) error {
	var s jsonschema.Schema
	if err := json.Unmarshal(schema, &s); err != nil {
		return err
	}
	r, err := s.Resolve(nil)
	if err != nil {
		return err
	}
	var v any
	if err := json.Unmarshal([]byte(said), &v); err != nil {
		return err
	}
	return r.Validate(v)
}
