package local

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"field/chain"
)

// Draw asks for a longer answer than Chat, held to the schema, and tells heard the whole of what has been said each time
// more of it has come, so that it can be shown piece by piece. most is the longest it may be, in the model's tokens.
// Unlike Chat's, the words are not checked against the schema: whoever reads them takes only what fits.
func (a *AI) Draw(ctx context.Context, system, user string, schema json.RawMessage, room, most int, heard func(string), before ...chain.Turn) (string, error) {
	messages := []map[string]string{{"role": "system", "content": system}}
	for _, t := range before {
		messages = append(messages, map[string]string{"role": "user", "content": t.Asked}, map[string]string{"role": "assistant", "content": t.Said})
	}
	messages = append(messages, map[string]string{"role": "user", "content": user})
	if a.openai { // whole at once: these programs differ too much in how they stream
		var out struct {
			Choices []struct {
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		}
		err := a.send(ctx, "POST", "/v1/chat/completions", map[string]any{"model": a.Model, "stream": false, "temperature": 0, "max_tokens": most,
			"response_format": map[string]any{"type": "json_schema", "json_schema": map[string]any{"name": "answer", "schema": schema}},
			"messages":        messages}, &out)
		if err == nil && len(out.Choices) == 0 {
			err = errRead
		}
		if err != nil {
			return "", err
		}
		heard(out.Choices[0].Message.Content)
		return out.Choices[0].Message.Content, nil
	}
	used.Lock()
	used.at[[2]string{a.base, a.Model}] = true
	used.Unlock()
	body, err := json.Marshal(map[string]any{"model": a.Model, "stream": true, "think": false, "keep_alive": "5m", "format": schema,
		"options":  options(room, most),
		"messages": messages})
	if err != nil {
		return "", err
	}
	q, err := http.NewRequestWithContext(ctx, "POST", a.base+"/api/chat", strings.NewReader(string(body)))
	if err != nil {
		return "", err
	}
	q.Header.Set("Content-Type", "application/json")
	res, err := a.web.Do(q)
	if err != nil {
		return "", errSilent
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", errRead
	}
	var said strings.Builder
	lines := bufio.NewScanner(io.LimitReader(res.Body, 4<<20))
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var part struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			Done        bool   `json:"done"`
			Error       string `json:"error"`
			RemoteModel string `json:"remote_model"`
			RemoteHost  string `json:"remote_host"`
		}
		if json.Unmarshal(lines.Bytes(), &part) != nil || part.Error != "" {
			return said.String(), errRead
		}
		if part.RemoteModel != "" || part.RemoteHost != "" {
			return "", errAway
		}
		if part.Message.Content != "" {
			said.WriteString(part.Message.Content)
			if strings.ContainsAny(part.Message.Content, "}]") { // only then can another block be complete
				heard(said.String())
			}
		}
		if part.Done {
			return said.String(), nil
		}
	}
	return said.String(), errSilent
}
