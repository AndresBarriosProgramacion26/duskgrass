//go:build windows

package main

// Going back after an update. Before one, what is needed to return is kept: a program's settings, or the name of the driver
// package that came. Each change is a line in the record (package history). Where there is no way back, the question says so
// before the yes.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	changelog "field/history"
	"field/keep"
	"field/queue"
	"field/shop"
	"field/yes"
)

func historyDir() string { return data("history" + apart) }
func copiesDir() string  { return data("kept" + apart) }

// record writes one line, and drops the copies that an older change of the same thing no longer needs.
func record(e changelog.Event) {
	e.Who, e.Source, e.Removal = "you", "duskgrass", "stays" // an update outlives Duskgrass
	old := changelog.Read(historyDir())
	if _, err := changelog.Add(historyDir(), e); err != nil {
		faultSaid("The record of changes could not be written")
		return
	}
	used := map[string]bool{}
	for _, c := range e.Kept {
		used[c.Path] = true
	}
	for _, o := range old {
		if o.Kind != e.Kind || o.Key != e.Key {
			for _, c := range o.Kept {
				used[c.Path] = true
			}
		}
	}
	for _, o := range old {
		for _, c := range o.Kept {
			if !used[c.Path] && filepath.Dir(c.Path) == copiesDir() {
				os.Remove(c.Path)
			}
		}
	}
	keep.Prune(copiesDir(), keep.All)
}

func forgetHistoryPlan(*hub, string) (yes.Question, func() error, error) {
	return yes.Question{Title: "Clear the record of changes?", Lines: []string{"The list, the settings copies and the old texts kept for going back are removed", "After this, Duskgrass can't take those updates back, or undo those file steps after a restart"}, Yes: "Clear it", Grave: true},
		func() error {
			if err := changelog.Clear(historyDir()); err != nil {
				return err
			}
			return os.RemoveAll(copiesDir())
		}, nil
}

/* ---------- programs ---------- */

// settingsOf finds a program's own settings folders.
func settingsOf(name, maker string) []string {
	return keep.Find([]string{os.Getenv("APPDATA"), os.Getenv("LOCALAPPDATA")}, name, maker)
}

// offers says whether winget still has that version.
func offers(ctx context.Context, id, version string) bool {
	if version == "" || strings.EqualFold(version, "Unknown") || strings.ContainsAny(version, "<> ") {
		return false
	}
	out, _, err := winget(ctx, "show", "--id", id, "--exact", "--versions")
	return err == nil && slices.Contains(shop.Versions(out), version)
}

// wayBack says in the question of an update whether it can be taken back, and keeps in w what that needs.
func wayBack(ctx context.Context, q *yes.Question, w *wingetArgs, maker string) {
	if !offers(ctx, w.ID, w.From) {
		q.Grave = true
		w.NoWay = "winget does not offer the version from before"
		q.Lines = append(q.Lines, "No way back: "+w.NoWay)
		return
	}
	q.Lines = append(q.Lines, "You can go back to "+w.From+" for as long as winget offers it")
	folders := settingsOf(w.Title, maker)
	switch err := keep.Fits(folders); {
	case len(folders) == 0:
		q.Lines = append(q.Lines, "Its settings folder was not found, so settings are not kept")
	case err != nil:
		q.Lines = append(q.Lines, "Settings are not kept: they are too large or can't be read while it runs")
	default:
		w.Settings = folders
		q.Lines = append(q.Lines, "A copy of its settings is kept. Close it first")
	}
}

// keepSettings makes the copy the question promised. Without it, nothing is updated.
func keepSettings(w wingetArgs) ([]changelog.Copy, error) {
	if !w.Record || len(w.Settings) == 0 {
		return nil, nil
	}
	path, size, sum, err := keep.Save(copiesDir(), w.Settings)
	if err != nil {
		return nil, errors.New("The settings of " + w.Title + " could not be copied, so it was not updated. Close it and ask again")
	}
	return []changelog.Copy{{Path: path, Size: size, Sum: sum}}, nil
}

/* ---------- drivers ---------- */

const listDrivers = `$ErrorActionPreference='Stop'
Get-CimInstance Win32_PnPSignedDriver | Where-Object { $_.InfName -like 'oem*.inf' } | ForEach-Object { $_.InfName.ToLower() } | Sort-Object -Unique`

var oemName = regexp.MustCompile(`^oem[0-9]{1,6}\.inf$`)

// driverPackages lists the added driver packages that devices run on. It needs no administrator.
func driverPackages(ctx context.Context) ([]string, error) {
	out, err := powershellSays(ctx, listDrivers)
	if err != nil {
		return nil, err
	}
	l := []string{}
	for _, s := range strings.Fields(out) {
		if oemName.MatchString(s) {
			l = append(l, s)
		}
	}
	return l, nil
}

/* ---------- taking one back ---------- */

const noWindowsBack = "Windows keeps this one: Update history, then Uninstall updates, where Windows allows it"

func openChange(id string) (changelog.Event, bool) {
	l := changelog.Open(changelog.Read(historyDir()))
	i := slices.IndexFunc(l, func(e changelog.Event) bool { return e.ID == id })
	if i < 0 {
		return changelog.Event{}, false
	}
	return l[i], true
}

func goBackPlan(_ *hub, id string) (q yes.Question, run func() error, err error) {
	e, ok := openChange(id)
	if !ok {
		return q, nil, errors.New("That can't be taken back. Look under Programs, Updates")
	}
	q = yes.Question{Lines: []string{}, Yes: "Go back"}
	ctx, stop := context.WithTimeout(context.Background(), 40*time.Second)
	defer stop()
	if err := stillSo(ctx, e); err != nil { // the line may be old: look at how the PC is now
		return q, nil, err
	}
	switch e.Kind {
	case "program":
		if !offers(ctx, e.Key, e.From) {
			return q, nil, errors.New("winget no longer offers " + e.Name + " " + e.From + ", so it stays as it is")
		}
		q.Title = "Go back to " + e.Name + " " + e.From + "?"
		q.Lines = append(q.Lines, "Version "+e.To+" is removed and "+e.From+" installed again", "Close it first")
		if len(e.Kept) > 0 {
			q.Lines = append(q.Lines, "Its settings from before the update come back. Today's are set aside beside them")
		} else {
			q.Lines = append(q.Lines, "Settings are not part of this: it keeps what it has, or loses them with the newer version")
		}
		q.Lines = append(q.Lines, "Files it has already converted to the newer version stay converted")
	case "driver":
		q.Title = "Go back from " + e.Name + "?"
		q.Lines = append(q.Lines, "The new driver package is removed, and Windows uses the one from before", "That device may stop for a moment", "Windows asks for administrator")
	default:
		return q, nil, errors.New("Duskgrass can't take that back")
	}
	return q, func() error {
		raw, err := json.Marshal(e.ID)
		if err != nil {
			return err
		}
		return later.Add(queue.Item{Kind: "go-back", Key: e.ID, Title: "Going back: " + e.Name, Args: raw})
	}, nil
}

func goBackLater(ctx context.Context, raw json.RawMessage, _ func(int64, int64)) (string, error) {
	var id string
	if json.Unmarshal(raw, &id) != nil {
		return "", errors.New("That could not be carried on")
	}
	e, ok := openChange(id)
	if !ok {
		return "", errors.New("There is nothing to go back to any more")
	}
	done := changelog.Event{Kind: e.Kind, Name: e.Name, Key: e.Key, From: e.To, To: e.From, Undoes: e.ID}
	if err := stillSo(ctx, e); err != nil {
		return "", err
	}
	switch e.Kind {
	case "program":
		if err := programBack(ctx, e); err != nil {
			return "", err
		}
		record(done)
		noteCheck("undo")
		return e.Name + " is back at " + e.From, nil
	case "driver":
		if !oemName.MatchString(e.Key) {
			return "", errors.New("The record names no driver package")
		}
		code, err := elevated("pnputil /delete-driver " + e.Key + " /uninstall; exit $LASTEXITCODE")
		if err != nil {
			return "", err
		}
		if code != 0 && code != 3010 {
			return "", errors.New("Windows would not remove the new driver. Device Manager's Roll back driver may")
		}
		record(done)
		noteCheck("undo")
		return "The driver from before is back" + map[bool]string{true: " after a restart"}[code == 3010], nil
	}
	return "", errors.New("Duskgrass can't take that back")
}

// stillSo checks that what the record says came is still there.
func stillSo(ctx context.Context, e changelog.Event) error {
	switch e.Kind {
	case "program":
		out, _, err := winget(ctx, "list", "--id", e.Key, "--exact")
		l := shop.Table(out)
		if err != nil || len(l) != 1 || e.To != "" && l[0].Version != e.To {
			return errors.New(e.Name + " has changed since that update, so it is left as it is")
		}
	case "driver":
		l, err := driverPackages(ctx)
		if err != nil || !slices.Contains(l, e.Key) {
			return errors.New("No device runs on that driver package any more, so there is nothing to take back")
		}
	}
	return nil
}

// programBack removes the new version and installs the old one. If the old one won't install, the new one is put back,
// so the person is not left without the program.
func programBack(ctx context.Context, e changelog.Event) error {
	for _, c := range e.Kept {
		if _, err := os.Stat(c.Path); err != nil {
			return errors.New("The kept settings of " + e.Name + " are gone, so nothing was changed")
		}
	}
	defer forgetApps()
	step := func(args ...string) bool {
		_, code, err := winget(ctx, append(args, "--id", e.Key, "--exact", "--silent")...)
		_, wrong := shop.Why(code)
		return err == nil && wrong == ""
	}
	if !step("uninstall") {
		return errors.New(e.Name + " could not be removed, so it stays at " + e.To + ". Close it and ask again")
	}
	if !step("install", "--version", e.From, "--accept-package-agreements") {
		if step("install", "--version", e.To, "--accept-package-agreements") {
			return errors.New(e.Name + " " + e.From + " would not install, so " + e.To + " was put back")
		}
		return errors.New(e.Name + " is not installed now: neither version would install. Find it under Programs")
	}
	for _, c := range e.Kept {
		if err := keep.Restore(c.Path, e.Touched); err != nil {
			return errors.New(e.Name + " is back at " + e.From + ", but its settings could not be put back. The copy is kept")
		}
	}
	return nil
}

type shownChange struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	What  string `json:"what"`
	Back  bool   `json:"back"`
	NoWay string `json:"noway,omitempty"`
}

// changesMade is the newest of the record, as the page shows it.
func changesMade() []shownChange {
	all := changelog.Read(historyDir())
	can := map[string]bool{}
	for _, e := range changelog.Open(all) {
		can[e.ID] = e.Kind == "program" || e.Kind == "driver"
	}
	out := []shownChange{}
	all = slices.DeleteFunc(all, func(e changelog.Event) bool { return e.Kind == stepKind || e.Kind == checkKind }) // Undo on the Files page is a step's way back, and a count has none
	for _, e := range all[:min(len(all), 30)] {
		what := e.At.Local().Format("2 Jan")
		switch {
		case e.Undoes != "":
			what += ", taken back"
		case e.From != "":
			what += ", " + e.From + " to " + e.To
		}
		out = append(out, shownChange{e.ID, e.Name, e.Kind, what, can[e.ID], e.NoWay})
	}
	return out
}

func goBackRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /updatehistory", func(w http.ResponseWriter, r *http.Request) {
		if !hidden(w) {
			give(w, changesMade(), nil)
		}
	})
}
