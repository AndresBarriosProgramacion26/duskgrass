//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"field/protect"
	"field/yes"

	"golang.org/x/sys/windows"
)

/* More of Windows' own virus protection, turned on after a yes (package protect). Duskgrass has no more rights than the
   person, so Windows asks too. What each setting was is written down first. */

func protectFile() string { return data("protection" + apart + ".json") }

func powershell() string {
	return filepath.Join(os.Getenv("SystemRoot"), `System32\WindowsPowerShell\v1.0\powershell.exe`)
}

// protection reads how Defender is set now. It needs no administrator.
var protection = func() (protect.State, error) {
	ctx, stop := context.WithTimeout(context.Background(), 30*time.Second)
	defer stop()
	c := exec.CommandContext(ctx, powershell(), "-NoProfile", "-NonInteractive", "-Command", protect.Script)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	out, err := c.Output()
	if err != nil {
		return protect.State{}, errors.New("Windows did not say how its protection is set")
	}
	return protect.Read(string(out))
}

// protectRun carries out one of package protect's scripts with Windows' own question.
var protectRun = func(script string) error {
	if apart != "" {
		return errors.New("A test copy leaves Windows as it is")
	}
	return asAdmin(powershell(), "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", script)
}

func protectNote() map[string]int {
	was := map[string]int{}
	if b, err := os.ReadFile(protectFile()); err == nil {
		json.Unmarshal(b, &was)
	}
	return was
}

func protectPlan(*hub, string) (q yes.Question, run func() error, err error) {
	s, err := protection()
	if err != nil {
		return q, nil, err
	}
	l := s.Missing()
	if len(l) == 0 {
		return q, nil, errors.New("All of these are on already")
	}
	q = yes.Question{Title: "Turn on more of Windows' protection?", Yes: "Turn it on", Done: "It is on. You can put it back under Privacy"}
	for _, i := range l {
		q.Lines = append(q.Lines, i.Title+". "+i.Lose)
	}
	q.Lines = append(q.Lines, "It is for everyone who uses this PC, so Windows asks for permission once")
	return q, func() error {
		script, was := s.TurnOn(l)
		for id, v := range protectNote() { // how it was before the first time is what counts
			was[id] = v
		}
		b, _ := json.Marshal(was)
		if writeFile(protectFile(), b) != nil {
			return errors.New("How it was could not be written down, so nothing changed")
		}
		if err := protectRun(script); err != nil {
			return err
		}
		return took(l, true)
	}, nil
}

// took reads again, because Windows can accept a setting and still not take it.
func took(l []protect.Item, on bool) error {
	now, err := protection()
	if err != nil {
		return err
	}
	var not []string
	for _, i := range l {
		if now.On(i) != on {
			not = append(not, i.Title)
		}
	}
	if len(not) > 0 {
		return errors.New("Windows did not take this: " + strings.Join(not, ", "))
	}
	return nil
}

func protectBackPlan(*hub, string) (q yes.Question, run func() error, err error) {
	s, err := protection()
	if err != nil {
		return q, nil, err
	}
	was := protectNote()
	script, l := s.PutBack(was)
	if len(l) == 0 {
		return q, nil, errors.New("Duskgrass has nothing turned on here to put back")
	}
	q = yes.Question{Title: "Put Windows' protection back as it was?", Yes: "Put it back", Grave: true, Lines: []string{"This PC is then less protected. These go back:"}}
	for _, i := range l {
		q.Lines = append(q.Lines, i.Title)
	}
	return q, func() error {
		if err := protectRun(script); err != nil {
			return err
		}
		os.Remove(protectFile())
		return nil
	}, nil
}

type protectRow struct {
	Name string `json:"name"`
	Note string `json:"note"`
	On   bool   `json:"on"`
}

type protectView struct {
	Rows []protectRow `json:"rows"`
	Add  bool         `json:"add"`  // something can still be turned on
	Back bool         `json:"back"` // something Duskgrass turned on can be put back
}

func shownProtection() (v protectView, err error) {
	s, err := protection()
	if err != nil {
		return v, err
	}
	for _, i := range protect.List {
		v.Rows = append(v.Rows, protectRow{i.Title, i.Why, s.On(i)})
	}
	_, l := s.PutBack(protectNote())
	v.Add, v.Back = len(s.Missing()) > 0, len(l) > 0
	return v, nil
}

func protectRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /protection", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		v, err := shownProtection()
		give(w, v, err)
	})
}
