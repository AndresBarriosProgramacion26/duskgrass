//go:build windows

package main

import (
	"net/http"
	"slices"
	"strings"

	"field/part"
	"field/services"
)

/* The web services most people use, by name (package services has the list). A program or a phone's app of that name
   comes first: this is for when there is neither. */

var _ = plugIn(piece{
	Part: part.Part{ID: "services", Name: "Web services by name", About: "Say WhatsApp, Gmail or Zoom and its page opens in your browser", Slot: part.Feature,
		Touches: &part.Touches{Net: []string{"internet"}}},
	routes: func(_ *hub, handle func(string, http.HandlerFunc), _ func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
		handle("GET /webnames", func(w http.ResponseWriter, r *http.Request) { give(w, services.List, nil) })
	},
})

// namedService is the service a name opens, while the part is on.
func namedService(name string) (services.Service, bool) {
	if !partOn("services") {
		return services.Service{}, false
	}
	return services.Find(name)
}

// onlyOnWeb gives the service a name would open when nothing on this PC or the phone answers to it.
func onlyOnWeb(name string) (services.Service, bool) {
	want := strings.ToLower(strings.TrimSpace(name))
	if _, cmd := appCommands(); cmd[name] != "" || want == "" ||
		slices.ContainsFunc(installedNames(), func(n string) bool { return strings.Contains(strings.ToLower(n), want) }) {
		return services.Service{}, false
	}
	if _, ok := onlyOnPhone(name); ok {
		return services.Service{}, false
	}
	return namedService(name)
}
