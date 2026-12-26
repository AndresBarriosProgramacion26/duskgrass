//go:build windows

package main

/* Backups that outlive the server: each new one is copied to this PC when both are on. What is copied and how it is
   checked is in field/hosting; this is when, over which connection, and what is said about it. */

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"field/flow"
	"field/hosting"
	"field/yes"

	"golang.org/x/sys/windows"
)

var offsite struct {
	one   sync.Mutex // one copy at a time
	mu    sync.Mutex
	waits map[string]string // why a service's copy did not happen last time
}

func copyWaits(id, why string) {
	offsite.mu.Lock()
	defer offsite.mu.Unlock()
	if offsite.waits == nil {
		offsite.waits = map[string]string{}
	}
	offsite.waits[id] = why
}

func whyNoCopy(id string) string {
	offsite.mu.Lock()
	defer offsite.mu.Unlock()
	return offsite.waits[id]
}

// copyMark is there while this service's backups are to be copied here: the yes for nightly backups is the yes for this.
func copyMark(id string) string { return data(filepath.Join("hosted", "copy-"+id)) }

func copyDir(id string) string {
	dir, err := serverCopiesDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, id+"-backups")
}

// sshStream runs a command on the server with a stream in or out, which can be large.
func sshStream(ctx context.Context, command string, in io.Reader, use func(io.Reader) error) error {
	args, err := sshArgs(serverSet())
	if err != nil {
		return err
	}
	exe, err := sshExe()
	if err != nil {
		return err
	}
	if command != "" {
		args[len(args)-1] = command
	}
	ctx, stop := context.WithTimeout(ctx, 12*time.Hour)
	defer stop()
	c := exec.CommandContext(ctx, exe, args...)
	c.SysProcAttr = &windows.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	c.WaitDelay = time.Second
	c.Stdin = in
	out, err := c.StdoutPipe()
	if err != nil {
		return err
	}
	if err := c.Start(); err != nil {
		return err
	}
	if use != nil {
		err = use(out)
	}
	if err != nil {
		stop()
	} else {
		io.Copy(io.Discard, out)
	}
	if e := c.Wait(); err == nil {
		err = e
	}
	return err
}

func readStore(s hosting.Service) (hosting.Store, error) {
	x, err := hosting.Script(hosting.Holds, s.ID, "")
	if err != nil {
		return hosting.Store{}, err
	}
	out, err := onServer(x, 2*time.Minute)
	if err != nil {
		return hosting.Store{}, err
	}
	return hosting.ReadStore(out)
}

// repoFiles are the names that are backups, without the two secrets that are fetched every time.
func repoFiles(names []string) (n int) {
	for _, x := range names {
		if strings.HasPrefix(x, "repo/") {
			n++
		}
	}
	return n
}

// copyOff brings this PC's copy up to the server's. anyway is the person saying to use the connection there is.
func copyOff(s hosting.Service, anyway bool) (string, error) {
	offsite.one.Lock()
	defer offsite.one.Unlock()
	dir := copyDir(s.ID)
	if dir == "" {
		return "", errors.New("It could not be written here")
	}
	st, err := readStore(s)
	if err != nil {
		copyWaits(s.ID, err.Error())
		return "", err
	}
	if st.Newest == "" {
		return "There is no backup to copy yet", nil
	}
	if err := st.Begin(dir, time.Now()); err != nil {
		return "", err
	}
	// once a week the whole copy is read again, so that a disk going bad is found while the server still has the files
	checked := filepath.Join(dir, "checked")
	if i, err := os.Stat(checked); err != nil || time.Since(i.ModTime()) > 7*24*time.Hour {
		if _, err := hosting.Verify(dir); err == nil {
			os.MkdirAll(dir, 0o700)
			os.WriteFile(checked, nil, 0o600)
		}
	}
	names, size := st.Missing(dir)
	done := func() (string, error) {
		if err := st.Settle(dir); err != nil {
			copyWaits(s.ID, err.Error())
			return "", err
		}
		copyWaits(s.ID, "")
		return "This PC has a checked copy of " + s.Name + "'s backups", nil
	}
	if repoFiles(names) == 0 && exists(filepath.Join(dir, "key")) {
		return done()
	}
	if why := later.Held(0); why != "" && !anyway {
		copyWaits(s.ID, why)
		return "", nil
	}
	x, err := hosting.Script(hosting.Take, s.ID, strings.Join(names, "\n"))
	if err != nil {
		return "", err
	}
	var note string
	finished := make(chan error, 1)
	jobs.start("Copying "+s.Name+" backups here", "", onlyWords(func(ctx context.Context, progress func(int64, int64)) (string, error) {
		err := os.MkdirAll(dir, 0o700)
		if err == nil {
			err = sshStream(ctx, "", strings.NewReader(x+"\n"), func(r io.Reader) error {
				return st.Unpack(dir, r, names, func(n int64) { progress(n, size) })
			})
		}
		if err == nil {
			note, err = done()
		}
		if err != nil {
			err = errors.New("The copy did not finish. What did arrive is kept, and the rest is fetched next time")
			copyWaits(s.ID, err.Error())
		}
		finished <- err
		return note, err
	}))
	err = <-finished
	return note, err
}

// copyAll is every copy that is wanted.
func copyAll() {
	for _, s := range hosting.Catalog {
		if exists(copyMark(s.ID)) && serverSet().Host != "" {
			copyOff(s, false)
		}
	}
}

// copyView is what the page says about one service's copy.
func copyView(id string) map[string]any {
	n := hosting.Copied(copyDir(id))
	return map[string]any{"on": exists(copyMark(id)), "newest": n, "wait": whyNoCopy(id)}
}

// copyLines are what waits when the newest copy off the server has grown old.
func copyLines(now time.Time) (l []flow.Item) {
	for _, s := range hosting.Catalog {
		i, err := os.Stat(copyMark(s.ID))
		if err != nil {
			continue
		}
		made, ok := hosting.Made(hosting.Copied(copyDir(s.ID)))
		title := "The newest copy of " + s.Name + " off the server is from " + made.Local().Format("2 January")
		if !ok {
			made, title = i.ModTime(), "There is no copy of "+s.Name+" off the server yet"
		}
		if now.Sub(made) < 72*time.Hour {
			continue
		}
		why := whyNoCopy(s.ID)
		if why == "" {
			why = "It is copied when this PC and the server are both on"
		}
		l = append(l, flow.Item{Kind: "offer", Title: title, Note: why, Area: "server"})
	}
	return l
}

// copyPlan asks before copying over whatever connection there is, or before giving a copy back to the server.
func copyPlan(verb string, s hosting.Service, st hosting.Status) (q yes.Question, run func() error, err error) {
	switch verb {
	case "copy":
		have, err := readStore(s)
		if err != nil {
			return q, nil, err
		}
		if have.Newest == "" {
			return q, nil, errors.New("There is no backup to copy yet")
		}
		_, size := have.Missing(copyDir(s.ID))
		q = yes.Question{Title: "Copy " + s.Name + "'s backups to this PC now?", Yes: "Copy now", Lines: []string{
			"About " + sizeWords(size) + " to fetch, into Documents, in Duskgrass server backups"}}
		if n := networkNow(); n.Metered {
			q.Lines = append(q.Lines, "Windows counts the data on "+n.Name+", as with a phone's hotspot")
		} else if n.Name != "" {
			q.Lines = append(q.Lines, "Over "+n.Name)
		}
		return q, func() error {
			go copyOff(s, true)
			return nil
		}, nil
	case "putback":
		dir := copyDir(s.ID)
		made, ok := hosting.Made(hosting.Copied(dir))
		if !ok {
			return q, nil, errors.New("There is no complete copy on this PC")
		}
		if len(st.Backups) > 0 {
			return q, nil, errors.New("The server already has backups of " + s.Name)
		}
		q = yes.Question{Title: "Put this PC's copy of " + s.Name + "'s backups on the server?", Yes: "Put it there", Lines: []string{
			"The newest in it is from " + made.Local().Format("2 January at 15:04"),
			"Then add " + s.Name + " and choose Go back to have its things again. Nothing on the server is overwritten"}}
		command, err := hosting.GiveCommand(s.ID)
		if err != nil {
			return q, nil, err
		}
		return q, func() error {
			jobs.start(q.Yes+": "+s.Name, "", onlyWords(func(ctx context.Context, _ func(int64, int64)) (string, error) {
				offsite.one.Lock()
				defer offsite.one.Unlock()
				r, w := io.Pipe()
				go func() { w.CloseWithError(hosting.Pack(dir, w)) }()
				err := sshStream(ctx, command, r, nil)
				r.Close()
				if err != nil {
					return "", errors.New("It could not be sent. Nothing on the server was changed")
				}
				return serviceDo(hosting.PutBack, s, "")
			}))
			return nil
		}, nil
	}
	return q, nil, errUnknown
}
