package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
)

var errClaude = errors.New("Claude did not answer")

// OwnPlan leaves out what would send the work to another account than the one Claude is signed in with, such as a paid key.
func OwnPlan(env []string) []string {
	return slices.DeleteFunc(slices.Clone(env), func(v string) bool {
		n := strings.ToUpper(v)
		return strings.HasPrefix(n, "ANTHROPIC_") || strings.HasPrefix(n, "CLAUDE_CODE_") || strings.HasPrefix(n, "CLAUDECODE=") || strings.HasPrefix(n, "AWS_BEARER_TOKEN_BEDROCK=")
	})
}

// Ask asks Claude Code once, with no tools, for words that fit the schema. exe is Claude Code and dir an empty folder for
// it to start in. ready prepares the command, and may be nil. heard is given each line it says, which tell what it used.
func (p Provider) Ask(ctx context.Context, exe, dir, system, user string, schema json.RawMessage, ready func(*exec.Cmd), heard func([]byte)) (string, error) {
	args := []string{"-p", "--restricted", "--strict-mcp-config", "--tools", "", "--permission-prompts", "none", "--no-session-persistence",
		"--system-prompt", system, "--output-format", "stream-json", "--verbose", "--json-schema", string(schema)}
	if p.Model != "" {
		args = append(args, "--model", p.Model)
	}
	c := exec.CommandContext(ctx, exe, args...)
	c.Dir, c.Env, c.Stdin = dir, OwnPlan(os.Environ()), strings.NewReader(user)
	if ready != nil {
		ready(c)
	}
	out, err := c.Output()
	type line struct {
		Type    string          `json:"type"`
		IsError bool            `json:"is_error"`
		Result  string          `json:"result"`
		Output  json.RawMessage `json:"structured_output"`
	}
	said, there := line{}, false
	for _, b := range bytes.Split(out, []byte("\n")) {
		var l line
		if json.Unmarshal(b, &l) != nil {
			continue
		}
		heard(b)
		if l.Type == "result" {
			said, there = l, true
		}
	}
	if !there {
		return "", errClaude
	}
	if said.IsError && strings.TrimSpace(said.Result) != "" { // such as a limit that was reached, in Claude's own words
		return "", errors.New(strings.TrimSpace(said.Result))
	}
	if err != nil || said.IsError || len(said.Output) == 0 {
		return "", errClaude
	}
	return string(said.Output), nil
}
