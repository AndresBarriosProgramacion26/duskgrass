//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/user"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/windows"

	"field/missed"
	"field/pcmap"
	"field/report"
	"field/vitals"
	"field/yes"
)

/* Reports and usage, see package report: what the person may hand on, and Duskgrass's own page on how it is doing. A
   report only ever leaves by the person's own hand. A weekly usage summary leaves only while its switch is on. */

// the pages whose opening is countedPages, by their names in web/page.js. An area or a note the person made is never countedPages.
var countedPages = []string{"ais", "behind", "bin", "bluetooth", "business", "copied", "devices", "doing", "drive", "earlier", "games", "keys",
	"knowledge", "layouts", "learned", "lighter", "map", "missed", "mixer", "network", "pc", "personal", "phone", "power",
	"privacy", "program", "programs", "quiet", "report", "running", "server", "settings", "sheet", "sound", "space", "terminal", "waiting", "wifi", "year"}

func countOpened(pages []string) {
	for _, p := range pages[:min(len(pages), 50)] {
		if slices.Contains(countedPages, p) {
			vitals.Took("open."+p, 0)
		}
	}
}

func lastSharedPath() string { return data("shared" + apart + ".json") }

func about() report.About {
	a := report.About{Build: "unknown"}
	if i, ok := debug.ReadBuildInfo(); ok {
		for _, s := range i.Settings {
			if s.Key == "vcs.revision" && len(s.Value) >= 8 {
				a.Build = s.Value[:8]
			}
		}
	}
	v := windows.RtlGetVersion()
	name := "Windows 10"
	if v.BuildNumber >= 22000 {
		name = "Windows 11"
	}
	a.Windows = fmt.Sprintf("%s, build %d", name, v.BuildNumber)
	return a
}

// ownNames are what a report takes out of the person's words wherever they stand.
func ownNames() (out []string) {
	if u, err := user.Current(); err == nil {
		name := u.Username[strings.LastIndexByte(u.Username, '\\')+1:]
		out = append(out, name, u.Name)
		out = append(out, strings.Fields(u.Name)...)
	}
	if pc, err := windows.ComputerName(); err == nil {
		out = append(out, pc)
	}
	return
}

// summary is the record of the last days days, today among them.
func summary(days int) report.Summary {
	return report.Sum(vitals.Read(healthPath()), time.Now().AddDate(0, 0, 1-days).Format(time.DateOnly))
}

// usage is the weekly summary, as the bytes that would be sent.
func usage() []byte {
	a := about()
	b, _ := json.MarshalIndent(struct {
		Build   string `json:"build"`
		Windows string `json:"windows"`
		report.Summary
	}{a.Build, a.Windows, summary(7)}, "", " ")
	return b
}

func (h *hub) sharing() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.set.ShareUsage
}

// shareWeekly sends the summary when the person has it switched on and one is due. Nothing is sent while the record of
// timings and errors is off.
func (h *hub) shareWeekly() {
	if apart == "" && h.sharing() && h.keeps("health") && report.Due(lastSharedPath(), time.Now()) {
		report.Send(&http.Client{Timeout: 20 * time.Second}, usage(), lastSharedPath()) // one that fails is tried again later
	}
}

// setSharing switches the weekly summary off at once, and on only after a yes to where it goes and what it holds.
func (h *hub) setSharing(on bool) error {
	set := func() error {
		h.mu.Lock()
		h.set.ShareUsage = on
		s := h.set
		h.mu.Unlock()
		h.poke()
		return s.save()
	}
	if !on {
		return set()
	}
	if report.To == "" {
		return errUnknown
	}
	_, err := questions.Ask(yes.Question{Title: "Share how you use Duskgrass?", Yes: "Share it", Lines: []string{
		"Once a week, counts and times go to " + report.To,
		"Which pages and actions were used, where faults happened, what was slow, and the Windows and Duskgrass builds",
		"No names, words, files or anything you typed. You can read each one on the page How Duskgrass is doing",
	}}, set)
	return err
}

func (h *hub) reportRoutes(mux *http.ServeMux, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /doing", func(w http.ResponseWriter, r *http.Request) {
		sent, _ := os.ReadFile(lastSharedPath())
		snags := 0
		if l, err := missed.List(missedPath(), time.Now()); err == nil {
			snags = len(l)
		}
		out := map[string]any{"record": summary(vitals.Days), "kept": h.keeps("health"), "upSeconds": int(time.Since(h.startedAt).Seconds()),
			"snags": snags, "to": report.To, "sharing": h.sharing(), "sent": string(sent)}
		if report.To != "" {
			out["next"] = string(usage())
		}
		give(w, out, nil)
	})
	mux.HandleFunc("POST /report/preview", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Words    string `json:"words"`
			Idea     bool   `json:"idea"`
			Place    string `json:"place"`
			Record   bool   `json:"record"`
			Hardware bool   `json:"hardware"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&b) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		bug := report.Bug{Idea: b.Idea, Words: b.Words, Place: b.Place}
		if b.Record {
			s := summary(vitals.Days)
			bug.Record = &s
		}
		if b.Hardware {
			var m report.Machine
			m.CPU, m.Graphics, m.MemoryGB, m.Screens = pcmap.Hardware()
			bug.Machine = &m
		}
		text, err := report.Text(about(), bug, ownNames()...)
		give(w, map[string]string{"text": text, "issues": report.Issues}, err)
	})
}
