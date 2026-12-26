//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"syscall"
	"time"

	"field/netsafe"
	"field/yes"

	"golang.org/x/sys/windows"
)

/* The network's own gaps, closed after a yes (package netsafe). Windows asks too, and how each thing was is written
   down first. Nothing here needs the internet to be put back. */

func netFile() string { return data("netsafe" + apart + ".json") }

var netState = func() (netsafe.State, error) {
	ctx, stop := context.WithTimeout(context.Background(), 30*time.Second)
	defer stop()
	c := exec.CommandContext(ctx, powershell(), "-NoProfile", "-NonInteractive", "-Command", netsafe.Script)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	out, err := c.Output()
	if err != nil {
		return netsafe.State{}, errors.New("Windows did not say how its network is set")
	}
	return netsafe.Read(string(out))
}

func netNote() map[string]string {
	was := map[string]string{}
	if b, err := os.ReadFile(netFile()); err == nil {
		json.Unmarshal(b, &was)
	}
	return was
}

func netPlan(*hub, string) (q yes.Question, run func() error, err error) {
	s, err := netState()
	if err != nil {
		return q, nil, err
	}
	l := s.Missing()
	if len(l) == 0 {
		return q, nil, errors.New("All of these are on already")
	}
	q = yes.Question{Title: "Close the gaps on this network?", Yes: "Turn it on", Done: "It is on. You can put it back under Privacy"}
	for _, i := range l {
		q.Lines = append(q.Lines, i.Title+". "+i.Lose)
	}
	q.Lines = append(q.Lines, "Windows asks for permission once")
	return q, func() error {
		script, was := s.TurnOn(l)
		for id, v := range netNote() { // how it was before the first time is what counts
			was[id] = v
		}
		b, _ := json.Marshal(was)
		if writeFile(netFile(), b) != nil {
			return errors.New("How it was could not be written down, so nothing changed")
		}
		if err := protectRun(script); err != nil {
			return err
		}
		now, err := netState()
		if err != nil {
			return err
		}
		for _, i := range l {
			if !now.On(i) {
				return errors.New("Windows did not take this: " + i.Title)
			}
		}
		return nil
	}, nil
}

func netBackPlan(*hub, string) (q yes.Question, run func() error, err error) {
	s, err := netState()
	if err != nil {
		return q, nil, err
	}
	script, l := s.PutBack(netNote())
	if len(l) == 0 {
		return q, nil, errors.New("Duskgrass has nothing changed here to put back")
	}
	q = yes.Question{Title: "Put the network back as it was?", Yes: "Put it back", Grave: true, Lines: []string{"This PC is then easier to spy on. These go back:"}}
	for _, i := range l {
		q.Lines = append(q.Lines, i.Title)
	}
	return q, func() error {
		if err := protectRun(script); err != nil {
			return err
		}
		os.Remove(netFile())
		return nil
	}, nil
}

func netRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /netsafe", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		s, err := netState()
		var v protectView
		if err == nil {
			for _, i := range netsafe.List {
				if s.Can(i) {
					v.Rows = append(v.Rows, protectRow{i.Title, i.Why, s.On(i)})
				}
			}
			_, l := s.PutBack(netNote())
			v.Add, v.Back = len(s.Missing()) > 0, len(l) > 0
		}
		give(w, v, err)
	})
}
