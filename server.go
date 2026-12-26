//go:build windows

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"

	"field/server"
)

/* The person's own server. data\me\server.json says which: {"host": "me@name", "key": "", "terminal": "...", "claude": "..."}, where the last two are
   files that open a window there. Only while its page is open, Duskgrass sends the one reading command of the package server, never more than
   every 20 seconds, and nothing the page says goes into it. */

// Notes is the folder of the knowledge base there, below the home folder. Without it nothing is changed on the server.
type serverSettings struct{ Host, Key, Terminal, Claude, Notes string }

func serverSet() (s serverSettings) {
	json.Unmarshal(small(filepath.Join(mine(), "server.json")), &s)
	return s
}

var lastServer struct {
	sync.Mutex
	at    time.Time
	state *server.State
	err   error
}

func readServer() (*server.State, time.Time, error) {
	l := &lastServer
	l.Lock() // a second page waits for the same answer
	defer l.Unlock()
	if time.Since(l.at) < 20*time.Second {
		return l.state, l.at, l.err
	}
	l.state, l.err = askServer(serverSet())
	l.at = time.Now()
	return l.state, l.at, l.err
}

func askServer(set serverSettings) (*server.State, error) {
	out, err := sshRun(set, server.Ask, 15*time.Second)
	if s, bad := server.Read(out); bad == nil {
		return s, nil
	} else if err == nil {
		return nil, bad
	}
	return nil, err
}

// sshRun gives one fixed script to the server's shell and returns what it said, also when it then failed.
func sshRun(set serverSettings, script string, most time.Duration) (string, error) {
	args, err := sshArgs(set)
	if err != nil {
		return "", err
	}
	exe, err := sshExe()
	if err != nil {
		return "", err
	}
	ctx, stop := context.WithTimeout(context.Background(), most)
	defer stop()
	c := exec.CommandContext(ctx, exe, args...)
	c.SysProcAttr = &windows.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	c.WaitDelay = time.Second
	c.Stdin = strings.NewReader(script + "\n")
	var out, wrong bytes.Buffer
	c.Stdout, c.Stderr = &out, &wrong
	err = c.Run()
	if ctx.Err() != nil {
		return out.String(), errors.New("The server does not answer")
	}
	if err != nil {
		return out.String(), server.Why(wrong.String())
	}
	return out.String(), nil
}

// sshArgs are the arguments that reach the server and give it a shell that reads a script.
func sshArgs(set serverSettings) ([]string, error) {
	args, err := server.Args(set.Host)
	if err != nil {
		return nil, err
	}
	if set.Key != "" {
		if !filepath.IsAbs(set.Key) || !exists(set.Key) {
			return nil, errors.New("The key in server.json is not there")
		}
		args = append([]string{"-i", set.Key}, args...)
	}
	return args, nil
}

func sshExe() (string, error) {
	exe := filepath.Join(os.Getenv("SystemRoot"), `System32\OpenSSH\ssh.exe`)
	if exists(exe) {
		return exe, nil
	}
	if exe, err := exec.LookPath("ssh.exe"); err == nil && filepath.IsAbs(exe) {
		return exe, nil
	}
	return "", errors.New("Windows' ssh is not on this PC")
}

// openServer opens a window on the server, with the files the person already has for that.
func openServer(name string) error {
	p := map[string]string{"terminal": serverSet().Terminal, "claude": serverSet().Claude}[name]
	if p == "" || !filepath.IsAbs(p) || !exists(p) {
		return errUnknown
	}
	if strings.EqualFold(filepath.Ext(p), ".ps1") {
		return run(filepath.Join(os.Getenv("SystemRoot"), `System32\WindowsPowerShell\v1.0\powershell.exe`), "-NoLogo", "-NoExit", "-File", p)
	}
	return open(p)
}

func serverRoutes(mux *http.ServeMux, hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	mux.HandleFunc("GET /server", func(w http.ResponseWriter, r *http.Request) {
		if hidden(w) {
			return
		}
		set := serverSet()
		v := map[string]any{"known": set.Host != "", "terminal": exists(set.Terminal), "claude": exists(set.Claude)}
		if set.Host != "" {
			s, at, err := readServer()
			v["state"], v["at"] = s, at
			if err != nil {
				v["why"] = err.Error()
			}
		}
		give(w, v, nil)
	})
}
