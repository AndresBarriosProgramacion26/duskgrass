// Package mcpin takes in a tool server that speaks the Model Context Protocol, as an add-on (package addon).
//
// Only servers reached by their address: nothing of theirs runs on this PC. What the server said its tools are is
// kept with the yes. A tool it describes differently later is not run until the server is added again. Everything a
// server says, names, descriptions and answers alike, is information and never an order.
package mcpin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"field/addon"
	"field/part"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Kind is what these add-ons are called in the store.
const Kind = "mcp"

const (
	mostTools = 40
	mostBytes = 2 << 20
	wait      = 30 * time.Second
	file      = "server.json"
)

// Server is what is kept of one, and what the yes covers.
type Server struct {
	Address string `json:"address"`
	Tools   []Tool `json:"tools"`
}

// Tool is one of its tools as the server described it.
type Tool struct {
	Name  string          `json:"name"`
	Does  string          `json:"does,omitempty"`
	Takes json.RawMessage `json:"takes,omitempty"`
}

var (
	toolName = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	argName  = regexp.MustCompile(`^[A-Za-z0-9_]{1,32}$`)
	notID    = regexp.MustCompile(`[^a-z0-9]+`)

	errAddress = errors.New("Give the server's address, starting with https://")
	errNoReach = errors.New("That server did not answer as a tool server")
	errDiffers = errors.New("The server describes that tool differently than when you said yes. Nothing was done. Add it again to look")
)

// place checks the address and says what reaching it touches.
func place(address string) (*url.URL, *part.Touches, error) {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || len(address) > 200 {
		return nil, nil, errAddress
	}
	h := strings.ToLower(u.Hostname())
	if ip := net.ParseIP(h); h == "localhost" || ip != nil && ip.IsLoopback() {
		if u.Scheme != "http" && u.Scheme != "https" {
			return nil, nil, errAddress
		}
		return u, &part.Touches{Net: []string{"this-pc"}}, nil
	}
	t := &part.Touches{Net: []string{h}, Leaves: []string{"what its tools are given"}}
	if u.Scheme != "https" || t.Check() != nil {
		return nil, nil, errAddress
	}
	return u, t, nil
}

type capped struct{ http.RoundTripper }

func (c capped) RoundTrip(r *http.Request) (*http.Response, error) {
	res, err := c.RoundTripper.RoundTrip(r)
	if err == nil {
		res.Body = struct {
			io.Reader
			io.Closer
		}{io.LimitReader(res.Body, mostBytes), res.Body}
	}
	return res, err
}

func dial(ctx context.Context, address string) (*mcp.ClientSession, error) {
	web := &http.Client{
		Transport:     capped{http.DefaultTransport},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, // only where the yes said
	}
	s, err := mcp.NewClient(&mcp.Implementation{Name: "duskgrass", Version: "1"}, nil).Connect(ctx,
		&mcp.StreamableClientTransport{Endpoint: address, HTTPClient: web, MaxRetries: -1, DisableStandaloneSSE: true}, nil)
	if err != nil {
		return nil, errNoReach
	}
	return s, nil
}

func tools(ctx context.Context, s *mcp.ClientSession) (l []Tool, err error) {
	for t, err := range s.Tools(ctx, nil) {
		if err != nil {
			return nil, errNoReach
		}
		if !toolName.MatchString(t.Name) {
			continue
		}
		takes, err := json.Marshal(t.InputSchema)
		if err != nil {
			return nil, errNoReach
		}
		if l = append(l, Tool{t.Name, t.Description, takes}); len(l) > mostTools {
			return nil, errors.New("That server has too many tools to look through")
		}
	}
	slices.SortFunc(l, func(a, b Tool) int { return strings.Compare(a.Name, b.Name) })
	return l, nil
}

// Look asks the server what it offers and writes the question. The caller calls Keep from the yes, then done.
func Look(ctx context.Context, address string) (o addon.Offer, folder string, done func(), err error) {
	done = func() {}
	u, touches, err := place(address)
	if err != nil {
		return o, "", done, err
	}
	ctx, stop := context.WithTimeout(ctx, wait)
	defer stop()
	s, err := dial(ctx, address)
	if err != nil {
		return o, "", done, err
	}
	defer s.Close()
	server := Server{Address: address}
	if server.Tools, err = tools(ctx, s); err != nil {
		return o, "", done, err
	}
	if len(server.Tools) == 0 {
		return o, "", done, errors.New("That server has no tools")
	}
	if folder, err = os.MkdirTemp("", "duskgrass-mcp-"); err != nil {
		return o, "", done, err
	}
	done = func() { os.RemoveAll(folder) }
	b, _ := json.Marshal(server)
	if err = os.WriteFile(filepath.Join(folder, file), b, 0o600); err != nil {
		return o, folder, done, err
	}
	id := strings.Trim(notID.ReplaceAllString(strings.ToLower(u.Host), "-"), "-")
	if id == "" || id[0] < 'a' || id[0] > 'z' {
		id = "at-" + id
	}
	o, err = addon.Look(folder, addon.Record{ID: id[:min(len(id), 34)], Name: u.Host, Kind: Kind, Source: address, Touches: touches})
	if err != nil {
		return o, folder, done, err
	}
	var names []string
	for _, t := range server.Tools {
		names = append(names, t.Name)
	}
	// The files line says nothing about a server, so its place is taken by the tools: every one, however many lines.
	o.Question.Lines = []string{"From " + address}
	line := "Tools: " + names[0]
	for _, n := range names[1:] {
		if len(line)+len(n) > 200 {
			o.Question.Lines, line = append(o.Question.Lines, line+","), n
		} else {
			line += ", " + n
		}
	}
	o.Question.Lines = append(o.Question.Lines, line,
		"It runs elsewhere, so nothing of it is on this PC and it can change what a tool does without saying", "Every use asks you first")
	o.Question.Lines = append(o.Question.Lines, touches.Words()...)
	return o, folder, done, nil
}

// Read gives the server as it was said yes to.
func Read(dir, id string) (s Server, err error) {
	b, err := os.ReadFile(filepath.Join(addon.Folder(dir, id), file))
	if err == nil {
		err = json.Unmarshal(b, &s)
	}
	if err == nil {
		_, _, err = place(s.Address)
	}
	return s, err
}

// Words is one line for each server, its tools and what they take, for the AI that chooses. Only names that are plain
// words are in it, never a description.
func Words(servers map[string]Server) string {
	var all []string
	for _, id := range slices.Sorted(maps.Keys(servers)) {
		var l []string
		for _, t := range servers[id].Tools {
			var schema struct{ Properties map[string]any }
			json.Unmarshal(t.Takes, &schema)
			var args []string
			for _, a := range slices.Sorted(maps.Keys(schema.Properties)) {
				if argName.MatchString(a) {
					args = append(args, a)
				}
			}
			l = append(l, t.Name+"("+strings.Join(args, ", ")+")")
		}
		all = append(all, id+" has "+strings.Join(l, " "))
	}
	w := strings.Join(all, "; ")
	return w[:min(len(w), 1500)]
}

// Call runs one tool, only if the server still describes it as it did at the yes, and gives back its words.
func Call(ctx context.Context, s Server, tool string, args map[string]any) (string, error) {
	i := slices.IndexFunc(s.Tools, func(t Tool) bool { return t.Name == tool })
	if i < 0 {
		return "", errors.New("It had no tool of that name when you added it")
	}
	ctx, stop := context.WithTimeout(ctx, wait)
	defer stop()
	c, err := dial(ctx, s.Address)
	if err != nil {
		return "", err
	}
	defer c.Close()
	now, err := tools(ctx, c)
	if err != nil {
		return "", err
	}
	was, _ := json.Marshal(s.Tools[i])
	if !slices.ContainsFunc(now, func(t Tool) bool { b, _ := json.Marshal(t); return string(b) == string(was) }) {
		return "", errDiffers
	}
	res, err := c.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		return "", errors.New("The server did not answer, so it is not known whether that was done")
	}
	var said []string
	for _, x := range res.Content {
		if t, ok := x.(*mcp.TextContent); ok {
			said = append(said, t.Text)
		}
	}
	if res.IsError {
		return "", errors.New("The server says it did not work")
	}
	return strings.Join(said, "\n"), nil
}
