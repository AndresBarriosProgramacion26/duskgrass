package plug

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

/* How an AI gets here. The running Duskgrass answers on this PC only and writes its address, with a key, to a file of the
   person. Agents start programs and talk to them over their input and output, so Bridge is such a program: it passes each
   call on to the running Duskgrass. */

const nameHeader = "Dusk-Ai"

// leftKey finds, in a call's context, the context that ends when the one who called hangs up. The SDK doesn't end a call's
// own context then, and a question nobody waits for must not stay open.
type leftKey struct{}

// Address is what the file holds.
type Address struct {
	URL string `json:"url"`
	Key string `json:"key"`
}

// Handler answers calls that carry the key. A web page can't reach it: it takes no request that names a page it came from.
func (h *Hub) Handler(key string) http.Handler {
	mcpd := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		name, _ := url.QueryUnescape(r.Header.Get(nameHeader))
		return h.Server(name)
	}, &mcp.StreamableHTTPOptions{Stateless: true})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.Host)
		given := []byte(r.Header.Get("Authorization"))
		if host != "127.0.0.1" || r.Header.Get("Origin") != "" || key == "" || subtle.ConstantTimeCompare(given, []byte("Bearer "+key)) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		mcpd.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), leftKey{}, r.Context())))
	})
}

type tagged struct {
	key, name string
	under     http.RoundTripper
}

func (t tagged) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+t.key)
	r.Header.Set(nameHeader, url.QueryEscape(t.name))
	return t.under.RoundTrip(r)
}

var errNotRunning = errors.New("Duskgrass is not running")

// reach connects to the running Duskgrass. The file is read each time, so a restart is no harm.
func reach(ctx context.Context, file, name string) (*mcp.ClientSession, error) {
	b, err := os.ReadFile(file)
	var a Address
	if err != nil || json.Unmarshal(b, &a) != nil {
		return nil, errNotRunning
	}
	if u, err := url.Parse(a.URL); err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" {
		return nil, errNotRunning // the key goes nowhere but this PC
	}
	web := &http.Client{
		Transport:     tagged{a.Key, name, &http.Transport{Proxy: nil, DisableKeepAlives: true}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	s, err := mcp.NewClient(&mcp.Implementation{Name: "duskgrass-bridge", Version: "1"}, nil).Connect(ctx,
		&mcp.StreamableClientTransport{Endpoint: a.URL, HTTPClient: web, MaxRetries: -1, DisableStandaloneSSE: true}, nil)
	if err != nil {
		return nil, errNotRunning
	}
	return s, nil
}

// Bridge serves one AI over t until it leaves.
func Bridge(ctx context.Context, file, name string, t mcp.Transport) error {
	name = Name(name)
	first, err := reach(ctx, file, name)
	if err != nil {
		return err
	}
	list, err := first.ListTools(ctx, nil)
	told := first.InitializeResult().Instructions
	first.Close()
	if err != nil {
		return errNotRunning
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "duskgrass", Version: "1"}, &mcp.ServerOptions{Instructions: told})
	for _, tool := range list.Tools {
		s.AddTool(tool, func(ctx context.Context, r *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			c, err := reach(ctx, file, name)
			if err == nil {
				defer c.Close()
				var res *mcp.CallToolResult
				if res, err = c.CallTool(ctx, &mcp.CallToolParams{Name: r.Params.Name, Arguments: r.Params.Arguments}); err == nil {
					return res, nil
				}
				err = errors.New("Duskgrass did not answer, so it is not known whether that was done")
			}
			return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}, nil
		})
	}
	return s.Run(ctx, t)
}
