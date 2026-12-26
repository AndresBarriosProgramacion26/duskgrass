//go:build windows

package main

import (
	"strings"
	"testing"

	"field/atlas"
	"field/changes"
	"field/pcmap"
)

// A made-up PC through the parts that turn readings into the map: what stops is followed back to the program.
func TestMapParts(t *testing.T) {
	installed := []Installed{{Name: "Example Notes", Version: "2.1", dir: `"C:\Program Files\Example Notes\"`}, {Name: "Wide", dir: `C:\Program Files`}}
	now := pcmap.Now{
		Apps:    []*pcmap.App{{ID: "notes", Title: "Notes", Kind: "app", Path: `C:\Program Files\Example Notes\notes.exe`}},
		Svcs:    []pcmap.Svc{{Key: "ExSync", Name: "Example Sync", Running: true}, {Key: "ExHelp", Name: "Example Helper", App: "notes", Needs: []string{"ExSync"}}},
		Listen:  []pcmap.Listen{{App: "notes", Port: 5005, Open: true}},
		Volumes: []pcmap.Volume{{Letter: "Q", Label: "Spare", Folders: []string{"Somebody"}}},
	}
	setup := []changes.Item{{Kind: "Device", Key: "d1", Name: "Example Adapter", Value: "has a problem"}, {Kind: "Driver", Key: "d1", Name: "Example Adapter", Value: "3"}}
	m := atlas.Join(programsPart(installed), runningPart(now, installed), setupPart(setup), startupPart([]Start{{Title: "Example Notes", value: "ExNotes", On: true}}, installed),
		changesPart([]changes.Change{{Kind: "Program", Name: "Example Notes", From: "2.0", To: "2.1"}}))

	n, ok := showNode(m, "service:exsync")
	if !ok || n.Name != "Example Sync" || len(n.Path) != 2 {
		t.Fatalf("the service and its way down: %+v", n)
	}
	var stops []string
	for _, x := range n.Stops {
		stops = append(stops, x.Name)
	}
	if got := strings.Join(stops, ","); got != "Example Helper" {
		t.Errorf("what goes if it goes: %q", got)
	}
	if from, _ := m.Edges("program:example notes"); len(from) != 1 || from[0].To != "app:notes" {
		t.Errorf("the process belongs to the program by its folder, and to no wider folder: %+v", from)
	}
	if x, _ := m.Node("device:d1"); x.State != "needs_you" {
		t.Errorf("a device with a problem says so: %+v", x)
	}
	if view := m.Without().About("what is on Spare (Q:)", mapRoom); strings.Contains(view, "Somebody") {
		t.Errorf("a folder name left the PC: %s", view)
	}
	if _, ok := showNode(m, "program:nothing"); ok {
		t.Error("a thing that is not there was shown")
	}
}
