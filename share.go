//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"field/beam"
	"field/nearby"
	"field/part"
	"field/yes"

	"golang.org/x/sys/windows"
)

/* Send this to…: chosen files or a copied text go to a phone or PC nearby, to a printer or to another program, and a
   phone or PC can send here. Phones and PCs need the free app LocalSend (package nearby). Looking and receiving happen
   only when the person asks, never on a network Windows calls public. Each send asks; a device's first delivery here
   asks, and a yes is remembered for that device. No AI is offered anything but opening the page. */

const receiveFor = 10 * time.Minute

var share struct {
	sync.Mutex
	paths   []string
	text    string
	looking bool
	devices []nearby.Device
	status  string // the last thing that happened, in words
	sending bool

	door  *nearby.Receiver
	until time.Time
	timer *time.Timer
	got   []arrived
}

type arrived struct {
	From string `json:"from"`
	Name string `json:"name,omitempty"`
	Path string `json:"path,omitempty"`
	Text string `json:"text,omitempty"`
}

var _ = plugIn(piece{
	Part: part.Part{ID: "send", Name: "Send this to", About: "Files and copied text to a phone, a PC, a printer or a program, and from them to here", Slot: part.Feature,
		Touches: &part.Touches{Net: []string{"this-network"}, Run: []string{"powershell", "notepad", "rundll32"}, Uses: []string{"clipboard"}, Leaves: []string{"what you choose to send goes to the device or printer you pick, on your own network"}}},
	actions: func() []action {
		return []action{
			{id: "sharing", words: "send something to a phone, another PC or a printer, or receive from one: opens that page. Name is empty", do: func(h *hub, _ string) error { h.send("page", "send"); return nil }},
			{id: "send-pick", private: true, do: pick},
			{id: "send-look", private: true, do: func(h *hub, _ string) error { look(h); return nil }},
			{id: "send-to", private: true, level: asks, plan: sendPlan},
			{id: "send-print", private: true, level: asks, plan: printPlan},
			{id: "send-open", private: true, do: plain(func(string) error {
				paths, _ := picked()
				if len(paths) != 1 {
					return errors.New("Choose one file for that")
				}
				return openWith(paths[0])
			})},
			{id: "receive-on", private: true, do: func(h *hub, _ string) error { return receiveOn(h) }},
			{id: "receive-off", do: plain(func(string) error { receiveOff(); return nil })},
			{id: "receive-forget", private: true, do: plain(forgetDevice)},
		}
	},
	routes: func(_ *hub, handle func(string, http.HandlerFunc), hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
		handle("GET /send", func(w http.ResponseWriter, r *http.Request) {
			if hidden(w) {
				return
			}
			printers, usual := printers()
			share.Lock()
			defer share.Unlock()
			names := []string{}
			for _, p := range share.paths {
				names = append(names, filepath.Base(p))
			}
			s := map[string]any{"names": names, "text": beginning(share.text), "looking": share.looking, "status": share.status,
				"devices": append([]nearby.Device{}, share.devices...), "printers": printers, "usual": usual,
				"got": append([]arrived{}, share.got...), "known": knownDevices()}
			if len(share.paths) == 1 {
				s["path"] = share.paths[0]
			}
			if share.door != nil {
				s["until"] = share.until.UnixMilli()
			}
			give(w, s, nil)
		})
	},
	turned: func(on bool) {
		if !on {
			receiveOff()
		}
	},
})

func beginning(s string) string {
	if r := []rune(s); len(r) > 80 {
		return string(r[:80]) + "…"
	}
	return s
}

func picked() ([]string, string) {
	share.Lock()
	defer share.Unlock()
	return slices.Clone(share.paths), share.text
}

func said(h *hub, status string) {
	share.Lock()
	share.status = status
	share.Unlock()
	h.send("send", time.Now().UnixNano())
}

// pick takes what is to be sent: files of one folder, or one of the copied texts.
func pick(h *hub, name string) error {
	var p struct {
		Dir    string   `json:"dir"`
		Names  []string `json:"names"`
		Copied int      `json:"copied"`
	}
	if json.Unmarshal([]byte(name), &p) != nil {
		return errUnknown
	}
	var paths []string
	var text string
	if p.Copied != 0 {
		t, ok := copies.Text(p.Copied)
		if !ok {
			return errors.New("That is no longer in the list")
		}
		text = t
	}
	for _, n := range p.Names {
		f, i, err := oneFile(p.Dir, n)
		if err != nil {
			return err
		}
		if !i.Mode().IsRegular() {
			return errors.New("Only files can be sent. Pack a folder into one first")
		}
		paths = append(paths, f)
	}
	if text == "" && len(paths) == 0 {
		return errors.New("Nothing was chosen to send")
	}
	share.Lock()
	share.paths, share.text, share.status = paths, text, ""
	share.Unlock()
	look(h)
	h.send("page", "send")
	return nil
}

// atHome is this PC's address, when the network it is on is one Windows does not call public. Whatever can't be told
// counts as public.
func atHome() (net.IP, error) {
	ip, err := beam.Home()
	if err != nil {
		return nil, err
	}
	ctx, end := context.WithTimeout(context.Background(), 8*time.Second)
	defer end()
	c := exec.CommandContext(ctx, filepath.Join(os.Getenv("SystemRoot"), `System32\WindowsPowerShell\v1.0\powershell.exe`), "-NoProfile", "-NonInteractive", "-Command",
		"(Get-NetConnectionProfile -InterfaceIndex (Get-NetIPAddress -IPAddress '"+ip.String()+"').InterfaceIndex).NetworkCategory")
	c.SysProcAttr = &windows.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	out, err := c.Output()
	if s := strings.TrimSpace(string(out)); err != nil || s != "Private" && s != "DomainAuthenticated" {
		return nil, errors.New("Windows does not call this network private, so Duskgrass stays hidden on it. If it is your own, set it to Private in Windows' network settings")
	}
	return ip, nil
}

var myself = sync.OnceValues(func() (nearby.Self, error) { return nearby.Load(data("nearby-id.pem"), "Duskgrass") })

// look finds the phones and PCs that have LocalSend open, and shows each as it answers.
func look(h *hub) {
	share.Lock()
	if share.looking || apart != "" {
		share.Unlock()
		return
	}
	share.looking, share.devices = true, nil
	share.Unlock()
	go func() {
		defer func() {
			share.Lock()
			share.looking = false
			share.Unlock()
			h.send("send", time.Now().UnixNano())
		}()
		self, err := myself()
		if err == nil {
			var ip net.IP
			if ip, err = atHome(); err == nil {
				_, err = self.Find(context.Background(), ip, func(d nearby.Device) {
					share.Lock()
					share.devices = append(share.devices, d)
					share.Unlock()
					h.send("send", time.Now().UnixNano())
				})
			}
		}
		if err != nil {
			said(h, err.Error())
		}
	}()
}

// wordsFor names what is chosen, for a question.
func wordsFor(paths []string, text string) (string, []string, error) {
	if text != "" {
		return "this text", []string{beginning(text)}, nil
	}
	if len(paths) == 0 {
		return "", nil, errors.New("Nothing was chosen to send")
	}
	lines := []string{}
	for _, p := range paths[:min(4, len(paths))] {
		lines = append(lines, p)
	}
	if n := len(paths) - len(lines); n > 0 {
		lines = append(lines, fmt.Sprintf("and %d more", n))
	}
	if len(paths) == 1 {
		return filepath.Base(paths[0]), lines, nil
	}
	return fmt.Sprintf("%d files", len(paths)), lines, nil
}

func sendPlan(h *hub, id string) (yes.Question, func() error, error) {
	paths, text := picked()
	what, lines, err := wordsFor(paths, text)
	if err != nil {
		return yes.Question{}, nil, err
	}
	share.Lock()
	i := slices.IndexFunc(share.devices, func(d nearby.Device) bool { return d.ID == id })
	var d nearby.Device
	if i >= 0 {
		d = share.devices[i]
	}
	share.Unlock()
	if i < 0 {
		return yes.Question{}, nil, errors.New("That device is not in the list any more. Look again")
	}
	q := yes.Question{Title: "Send " + what + " to " + d.Name + "?", Yes: "Send", Lines: append(lines, "At "+d.Addr+", encrypted, over your own network. That device asks too")}
	return q, func() error {
		self, err := myself()
		if err != nil {
			return err
		}
		share.Lock()
		if share.sending {
			share.Unlock()
			return errors.New("Something is being sent already")
		}
		share.sending = true
		share.Unlock()
		items := []nearby.Item{}
		for _, p := range paths {
			items = append(items, nearby.Item{Path: p})
		}
		if text != "" {
			items = []nearby.Item{{Text: text}}
		}
		said(h, "Waiting for "+d.Name+" to accept")
		go func() {
			defer func() { share.Lock(); share.sending = false; share.Unlock() }()
			ctx, end := context.WithTimeout(context.Background(), time.Hour)
			defer end()
			shown := int64(-1)
			err := self.Send(ctx, d, items, func(done, total int64) {
				if part := done * 100 / max(total, 1); part != shown {
					shown = part
					said(h, fmt.Sprintf("Sending to %s: %d%%", d.Name, part))
				}
			})
			if err != nil {
				said(h, "Not sent to "+d.Name+": "+err.Error())
				return
			}
			said(h, "Sent "+what+" to "+d.Name)
		}()
		return nil
	}, nil
}

/* Receiving. */

func devicesFile() string { return data("nearby-known.json") }

var devicesLock sync.Mutex

// knownDevices are those the person has said yes to, by the fingerprint each proves.
func knownDevices() map[string]string {
	m := map[string]string{}
	if b, err := os.ReadFile(devicesFile()); err == nil {
		json.Unmarshal(b, &m)
	}
	return m
}

func keepDevice(id, name string) error {
	devicesLock.Lock()
	defer devicesLock.Unlock()
	m := knownDevices()
	if name == "" {
		delete(m, id)
	} else {
		m[id] = name
	}
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(devicesFile()), 0o700); err != nil {
		return err
	}
	return os.WriteFile(devicesFile(), b, 0o600)
}

func forgetDevice(id string) error { return keepDevice(id, "") }

func allowed(ctx context.Context, o nearby.Offered) bool {
	if _, ok := knownDevices()[o.From.ID]; ok {
		return true
	}
	lines := []string{"It calls itself that, at " + o.From.Addr}
	if o.Text != "" {
		lines = append(lines, "A message: "+beginning(o.Text))
	} else {
		lines = append(lines, o.Names[:min(4, len(o.Names))]...)
		if n := len(o.Names) - 4; n > 0 {
			lines = append(lines, "and "+strconv.Itoa(n)+" more")
		}
		lines = append(lines, sizeWords(o.Size)+", to your Downloads")
	}
	lines = append(lines, "After a yes, what this device sends while you are receiving is taken without asking")
	ok, err := questions.Wait(ctx, yes.Question{Title: "Take this from " + o.From.Name + "?", Yes: "Take it", Lines: lines})
	return ok && err == nil && keepDevice(o.From.ID, o.From.Name) == nil
}

func receiveOn(h *hub) error {
	if apart != "" {
		return errTest
	}
	self, err := myself()
	if err != nil {
		return err
	}
	ip, err := atHome()
	if err != nil {
		return err
	}
	dir, err := windows.KnownFolderPath(windows.FOLDERID_Downloads, 0)
	if err != nil {
		return errors.New("Windows did not say where Downloads is")
	}
	receiveOff()
	door, err := self.Receive(ip, dir, allowed, func(g nearby.Got) {
		share.Lock()
		for _, p := range g.Files {
			// Marked as come from outside, so Windows warns before a program among them runs.
			os.WriteFile(p+":Zone.Identifier", []byte("[ZoneTransfer]\r\nZoneId=3\r\n"), 0o600)
			share.got = append(share.got, arrived{From: g.From, Name: filepath.Base(p), Path: p})
		}
		if g.Text != "" {
			share.got = append(share.got, arrived{From: g.From, Text: g.Text})
		}
		share.got = share.got[max(0, len(share.got)-30):]
		share.Unlock()
		said(h, "Received from "+g.From)
	})
	if err != nil {
		return err
	}
	share.Lock()
	share.door, share.until = door, time.Now().Add(receiveFor)
	share.timer = time.AfterFunc(receiveFor, func() { receiveOff(); h.send("send", time.Now().UnixNano()) })
	share.Unlock()
	h.send("send", time.Now().UnixNano())
	return nil
}

func receiveOff() {
	share.Lock()
	defer share.Unlock()
	if share.door != nil {
		share.timer.Stop()
		share.door.Stop()
		share.door = nil
	}
}
