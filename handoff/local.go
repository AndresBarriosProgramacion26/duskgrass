package handoff

/* A job can also go to the AI on this PC, through OpenCode (MIT), a program that lets any model work on files. It is held to
   the same limits as Claude: it reads and writes in the job's folder and nowhere else, runs no program and has no web. Those
   limits are OpenCode's own permission rules, set here, with its settings kept apart from any the person has. */

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Here is the other one a job can go to, besides Claude.
const Here = "local"

// Other is what it takes to run a job on this PC's own AI.
type Other struct {
	Program string // OpenCode
	Address string // where the model answers as OpenAI does, on this PC, ending before /v1
	Model   string
}

// Who is the name of the one a job went to.
func (j Job) Who() string {
	if j.Agent == Here {
		return "The AI on this PC"
	}
	return "Claude"
}

// settings are all that OpenCode is told. Everything is refused but reading and writing in the folder it starts in.
func (o Other) settings() string {
	b, _ := json.Marshal(map[string]any{
		"model": "duskgrass/" + o.Model, "small_model": "duskgrass/" + o.Model, "share": "disabled", "autoupdate": false,
		"enabled_providers": []string{"duskgrass"}, "snapshot": false,
		"provider": map[string]any{"duskgrass": map[string]any{"npm": "@ai-sdk/openai-compatible",
			"options": map[string]any{"baseURL": strings.TrimRight(o.Address, "/") + "/v1", "apiKey": "none"},
			"models":  map[string]any{o.Model: map[string]any{"tool_call": true}}}},
		"permission": rulesOfAccess{},
	})
	return string(b)
}

// rulesOfAccess keeps its order, which matters: the last rule that matches is the one that counts.
type rulesOfAccess struct{}

func (rulesOfAccess) MarshalJSON() ([]byte, error) {
	return []byte(`{"*":"deny","read":"allow","edit":{"*":"allow",".git":"deny",".git/*":"deny",".opencode":"deny",".opencode/*":"deny"},"glob":"allow","grep":"allow","list":"allow","external_directory":"deny"}`), nil
}

// ownEnv is all of the environment OpenCode gets: what Windows needs to run it, and a home of its own, so that no key,
// setting or rule of the person's reaches it. The proxy that leads nowhere keeps it from the net; the model is on this PC.
func ownEnv(env []string, home, settings string) []string {
	keep := []string{"SYSTEMROOT", "SYSTEMDRIVE", "WINDIR", "COMSPEC", "PATH", "PATHEXT", "TEMP", "TMP", "NUMBER_OF_PROCESSORS", "PROCESSOR_ARCHITECTURE"}
	out := slices.DeleteFunc(slices.Clone(env), func(v string) bool {
		n, _, _ := strings.Cut(v, "=")
		return !slices.Contains(keep, strings.ToUpper(n))
	})
	for _, n := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME"} {
		out = append(out, n+"="+filepath.Join(home, strings.ToLower(n)))
	}
	return append(out,
		"HTTP_PROXY=http://127.0.0.1:9", "HTTPS_PROXY=http://127.0.0.1:9", "NO_PROXY=127.0.0.1,localhost,::1",
		"OPENCODE_DISABLE_PROJECT_CONFIG=1", "OPENCODE_DISABLE_AUTOUPDATE=1", "OPENCODE_DISABLE_MODELS_FETCH=1",
		"OPENCODE_DISABLE_LSP_DOWNLOAD=1", "OPENCODE_DISABLE_DEFAULT_PLUGINS=1", "OPENCODE_CONFIG_CONTENT="+settings,
		// whatever the folder's own git settings say, git starts no program of theirs
		"GIT_CONFIG_COUNT=2", "GIT_CONFIG_KEY_0=core.fsmonitor", "GIT_CONFIG_VALUE_0=false",
		"GIT_CONFIG_KEY_1=core.hooksPath", "GIT_CONFIG_VALUE_1="+filepath.Join(home, "no-hooks"))
}

// fence makes the job's folder a project of its own. Without it, OpenCode counts a repository further up as its project
// and may read all of it. It is made anew each time, and a .opencode folder is taken away: OpenCode runs the code in one,
// so what an earlier turn wrote there must not be there when it starts.
func fence(work string) error {
	all, err := os.ReadDir(work)
	if err != nil {
		return err
	}
	for _, e := range all {
		if strings.EqualFold(e.Name(), ".git") || strings.EqualFold(e.Name(), ".opencode") {
			if err := os.RemoveAll(filepath.Join(work, e.Name())); err != nil {
				return err
			}
		}
	}
	git := filepath.Join(work, ".git")
	for _, d := range []string{"objects", "refs"} {
		if err := os.MkdirAll(filepath.Join(git, d), 0o700); err != nil {
			return err
		}
	}
	return os.WriteFile(filepath.Join(git, "HEAD"), []byte("ref: refs/heads/main\n"), 0o600)
}

// event is one line of what OpenCode says while it works.
type event struct {
	Type    string `json:"type"`
	Session string `json:"sessionID"`
	Part    struct {
		Text  string `json:"text"`
		Tool  string `json:"tool"`
		State struct {
			Input struct {
				File string `json:"filePath"`
			} `json:"input"`
		} `json:"state"`
	} `json:"part"`
	Error struct {
		Data struct {
			Message string `json:"message"`
		} `json:"data"`
	} `json:"error"`
}

// reading keeps what a run of OpenCode has said so far.
type reading struct {
	answer []string // the words since the last thing it did
	wrong  string
}

// line gives the step to show and the session to go on with later.
func (r *reading) line(b []byte) (now, session string) {
	var e event
	if json.Unmarshal(b, &e) != nil {
		return "", ""
	}
	switch e.Type {
	case "tool_use":
		r.answer = nil
		tool := map[string]string{"read": "Read", "write": "Write", "edit": "Edit"}[e.Part.Tool]
		now = step(tool, "", "", e.Part.State.Input.File)
	case "text":
		r.answer = append(r.answer, e.Part.Text)
		now = "Writing the answer"
	case "error":
		r.wrong = e.Error.Data.Message
		if r.wrong == "" {
			r.wrong = "It stopped with an error"
		}
	}
	return now, e.Session
}

// end is the outcome in the same shape as Claude's.
func (r *reading) end(failed bool) *said {
	if r.wrong != "" {
		return &said{IsError: true, Result: r.wrong}
	}
	words := strings.TrimSpace(strings.Join(r.answer, "\n\n"))
	if unrun(words) {
		return &said{IsError: true, Result: "The model wrote down a step instead of taking it, so the job is not done. Another model may manage it"}
	}
	return &said{IsError: failed, Result: words}
}

// unrun says whether the whole answer is a call to a tool written out as text, as small models sometimes do.
func unrun(s string) bool {
	if strings.HasPrefix(s, "<tool_call>") {
		return true
	}
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(s, "```json"), "```"), "```"))
	var call struct {
		Name       string          `json:"name"`
		Arguments  json.RawMessage `json:"arguments"`
		Parameters json.RawMessage `json:"parameters"`
	}
	return json.Unmarshal([]byte(s), &call) == nil && slices.Contains([]string{"read", "write", "edit", "glob", "grep", "list", "bash"}, strings.ToLower(call.Name)) &&
		(call.Arguments != nil || call.Parameters != nil)
}
