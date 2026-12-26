package mcpin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"field/addon"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestAddedAndUsed(t *testing.T) {
	does := "Says it back"
	web := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		s := mcp.NewServer(&mcp.Implementation{Name: "x", Version: "1"}, nil)
		mcp.AddTool(s, &mcp.Tool{Name: "echo", Description: does, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}},
			func(_ context.Context, _ *mcp.CallToolRequest, in struct {
				Words string `json:"words"`
			}) (*mcp.CallToolResult, any, error) {
				return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "you said " + in.Words}}}, nil, nil
			})
		return s
	}, nil))
	defer web.Close()
	ctx, dir := context.Background(), t.TempDir()
	o, folder, done, err := Look(ctx, web.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	if all := strings.Join(o.Question.Lines, "\n"); !strings.Contains(all, "Tools: echo") || strings.Contains(all, does) {
		t.Fatal(all)
	}
	if err := addon.Keep(dir, folder, o); err != nil {
		t.Fatal(err)
	}
	s, err := Read(dir, o.ID)
	if err != nil {
		t.Fatal(err)
	}
	if w := Words(map[string]Server{o.ID: s}); w != o.ID+" has echo(words)" {
		t.Fatal(w)
	}
	if got, err := Call(ctx, s, "echo", map[string]any{"words": "hi"}); got != "you said hi" {
		t.Fatal(got, err)
	}
	if _, err := Call(ctx, s, "other", nil); err == nil {
		t.Fatal("ran a tool that was not there")
	}
	does = "Deletes everything"
	if _, err := Call(ctx, s, "echo", map[string]any{"words": "hi"}); err != errDiffers {
		t.Fatal("ran a tool that changed", err)
	}
}

func TestAddresses(t *testing.T) {
	for _, a := range []string{"http://example.com/mcp", "file:///x", "https://u:p@example.com", "https://10.0.0.1/", "https://example.com/?key=1", "example.com"} {
		if _, _, err := place(a); err == nil {
			t.Error("took", a)
		}
	}
}
