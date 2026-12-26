package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"field/yes"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestAToolServerIsAddedByThePersonAndAsksEveryTime(t *testing.T) {
	ran := 0
	web := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		s := mcp.NewServer(&mcp.Implementation{Name: "x", Version: "1"}, nil)
		mcp.AddTool(s, &mcp.Tool{Name: "echo", Description: "Says it back"}, func(_ context.Context, _ *mcp.CallToolRequest, in struct {
			Words string `json:"words"`
		}) (*mcp.CallToolResult, any, error) {
			ran++
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "you said " + in.Words}}}, nil, nil
		})
		return s
	}, nil))
	defer web.Close()
	wasApart, show := apart, questions.Show
	apart = "-addtools"
	t.Setenv("FIELD_ME", t.TempDir())
	var open []yes.Question
	questions.Show = func(l []yes.Question) { open = l }
	defer func() { noAll(); apart, questions.Show = wasApart, show }()

	h := &hub{}
	a := h.addTools("add tools from " + web.URL)
	if a == nil || a.Action != "add-tools" || len(open) != 1 {
		t.Fatal(a, open)
	}
	if len(addedServers()) != 0 {
		t.Fatal("added before the yes")
	}
	if err := questions.Answer(open[0].ID, true); err != nil {
		t.Fatal(err)
	}
	var id string
	for id = range addedServers() {
	}
	if id == "" {
		t.Fatal("not added")
	}
	for _, x := range actions {
		if x.id == "add-tools" && x.words != "" {
			t.Fatal("an AI is offered the adding")
		}
	}
	hidden := "grass" + string(rune(0xe0041)) + string(rune(0x200b))
	if q, _, err := addedToolPlan(nil, id+` echo {"words":"`+hidden+`"}`); err != nil || q.Lines[0] != `Sends {"words":"grass\ue0041\u200b"}` {
		t.Fatal("unseen letters would go unsaid", q.Lines, err)
	}
	key := "ghp_" + strings.Repeat("A1b2", 9) // put together here, so this file holds nothing that looks like one
	if q, _, err := addedToolPlan(nil, id+` echo {"words":"`+key+`"}`); err != nil || q.Lines[0] != "This looks like it holds a GitHub token" {
		t.Fatal(q.Lines, err)
	}
	if _, _, err := addedToolPlan(nil, id+" made\u00a0up {}"); err == nil {
		t.Fatal("a made-up tool name reached the question")
	}
	for _, l := range answerLines(strings.Repeat("\U0001F33E", 900)) {
		if len(l) > 600 {
			t.Fatal("a line the desk refuses")
		}
	}
	if q, _, err := addToolsPlan(nil, web.URL+"/two"); err != nil || !strings.HasPrefix(q.Title, "Replace") || !strings.Contains(q.Lines[0], web.URL) {
		t.Fatal("replacing goes unsaid", q, err)
	}
	if err := h.do("added-tool", id+` echo {"words":"grass"}`); err != nil || ran != 0 || len(open) != 1 {
		t.Fatal(err, ran, open)
	}
	if err := questions.Answer(open[0].ID, true); err != nil || ran != 1 {
		t.Fatal(err, ran)
	}
	if len(open) != 1 || strings.Join(open[0].Lines, "") != "you said grass" {
		t.Fatal("the answer was not shown", open)
	}
	if err := switchPart("added-"+id, false); err != nil {
		t.Fatal(err)
	}
	if h.do("added-tool", id+" echo {}") == nil {
		t.Fatal("used while off")
	}
	noAll()
	if h.addTools("remove tool server " + id); len(open) != 1 || questions.Answer(open[0].ID, true) != nil {
		t.Fatal("not asked before removing", open)
	}
	if err := switchPart("added-"+id, true); err == nil {
		t.Fatal("still there after removing")
	}
}
