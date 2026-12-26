//go:build windows

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"sync"
	"time"

	"field/blocks"
	"field/chain"
	"field/providers"
)

/* An answer drawn as a small panel, out of the blocks in the package blocks. The page gets each block as it is ready. */

var panels struct {
	sync.Mutex
	n    int
	stop context.CancelFunc
	last chain.Turn // the panel before this one, for "now as a chart"
	at   time.Time
}

type panelNews struct {
	ID string `json:"id"`
	blocks.Panel
	Done bool   `json:"done"`
	By   string `json:"by"`
	Why  string `json:"why,omitempty"`
}

// panelActions are what a button in a panel may do, with the names each takes. Each goes through h.do, as a click does.
func panelActions() blocks.Actions {
	may := blocks.Actions{
		"mute": {}, "unmute": {}, "put-away": {"downloads", "desktop"},
		"session": nil, "remind": nil, "files": nil, "web": nil,
		"page": {"waiting", "pc", "server", "claude", "network", "privacy", "devices", "settings", "running", "programs", "sound"},
	}
	var modeNames, gameNames []string
	for _, x := range modes() {
		modeNames = append(modeNames, x.Name)
	}
	for _, x := range games() {
		gameNames = append(gameNames, x.Name)
	}
	apps, _ := appCommands()
	for action, names := range map[string][]string{"mode": modeNames, "app": apps, "game": gameNames} {
		if len(names) > 0 { // an empty list would mean a button with no name
			may[action] = names
		}
	}
	return may
}

// fill puts this PC's own readings into the blocks that show them. The AI never says what they are.
func fill(p *blocks.Panel) {
	for i := range p.Blocks {
		b := &p.Blocks[i]
		switch {
		case b.Type == "control" && b.What == "volume":
			if s := sound(); s != nil {
				b.Now = &s.Level
			}
		case b.Type == "control" && b.What == "brightness":
			if c := screenLight(); c != nil {
				if n, err := strconv.ParseFloat(fmt.Sprint(c.Value), 64); err == nil {
					v := int(n + .5)
					b.Now = &v
				}
			}
		case b.Type == "meter" && b.What == "memory":
			if used, total := memory(); total > 0 {
				b.Reading = []blocks.Row{reading("Memory", used, total)}
			}
		case b.Type == "meter" && b.What == "disks":
			for _, d := range drives() {
				if !d.cloud && d.Size > 0 {
					b.Reading = append(b.Reading, reading(d.Letter+": "+d.Label, d.Size-d.Free, d.Size))
				}
			}
		}
	}
}

func reading(title string, used, total uint64) blocks.Row {
	const gb = 1 << 30
	return blocks.Row{Title: title, Note: fmt.Sprintf("%.0f of %.0f GB used", float64(used)/gb, float64(total)/gb), Part: float64(used) / float64(total)}
}

// wantsPanel asks, before anything else, whether q wants a panel. A cloud AI is not asked a second time: it gets "show"
// among the ask box's own rules. When the question can't be answered, the request goes the usual way.
func (h *hub) wantsPanel(ctx context.Context, q, m string, who providers.Provider) bool {
	if blocks.Named(q) {
		return true
	}
	if who.Cloud() {
		return false
	}
	said, err := chat(ctx, m, blocks.WantsRules, q, blocks.WantsSchema, 6144)
	return err == nil && blocks.Wanted(said)
}

// drawPanel starts drawing the answer to q and says which panel it will be. A newer one stops the one before.
func (h *hub) drawPanel(q string, who providers.Provider) string {
	panels.Lock()
	if panels.stop != nil {
		panels.stop()
	}
	panels.n++
	n, id := panels.n, "p"+strconv.Itoa(panels.n)
	ctx, stop := context.WithTimeout(context.Background(), 2*time.Minute)
	panels.stop = stop
	var before []chain.Turn
	if time.Since(panels.at) < 10*time.Minute {
		before = []chain.Turn{panels.last}
	}
	panels.Unlock()

	go func() {
		defer stop()
		may := panelActions()
		rules, schema := blocks.Rules(blocks.Typed, may), blocks.Schema(blocks.Typed, may)
		by := "the AI on this PC"
		if who.Cloud() {
			by = who.Name
		}
		sent := 0
		news := func(said string, done bool, why string) {
			p := blocks.Parse(said, blocks.Typed, may)
			if !done && len(p.Blocks) == sent {
				return
			}
			sent = len(p.Blocks)
			panels.Lock()
			latest := n == panels.n
			panels.Unlock()
			if latest {
				fill(&p)
				h.send("panel", panelNews{ID: id, Panel: p, Done: done, By: by, Why: why})
			}
		}
		var said string
		var err error
		began := time.Now()
		if who.Cloud() {
			said, err = askBox(ctx, who, rules, q, schema, before)
		} else {
			a, e := theAI(ctx, "")
			if err = e; err == nil {
				said, err = a.Draw(ctx, rules, q, schema, 6144, 900, func(s string) { news(s, false, "") }, before...)
			}
		}
		tookFor(who.Name, time.Since(began))
		why := ""
		switch p := blocks.Parse(said, blocks.Typed, may); {
		case len(p.Blocks) == 0 && err != nil:
			why = err.Error()
		case len(p.Blocks) == 0:
			why = "Nothing could be drawn for that. Ask it another way"
		case !json.Valid([]byte(said)):
			why = "This is only part of the answer. Ask for less at once"
		default:
			if b, e := json.Marshal(p); e == nil && len(b) < 3000 {
				panels.Lock()
				panels.last, panels.at = chain.Turn{Asked: q, Said: string(b)}, time.Now()
				panels.Unlock()
			}
		}
		news(said, true, why)
	}()
	return id
}

// forgetPanel drops what was drawn, when the person hides the details.
func forgetPanel() {
	panels.Lock()
	defer panels.Unlock()
	panels.last, panels.at = chain.Turn{}, time.Time{}
}
