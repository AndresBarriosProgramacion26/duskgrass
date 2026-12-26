//go:build windows

package pcmap

import (
	"encoding/binary"
	"net"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unsafe"

	"field/procs"

	"golang.org/x/sys/windows"
)

type proc struct {
	pid, ppid        uint32
	name             string
	mem              uint64
	cpu100ns, start  int64
	io               uint64
	threads, session uint32
}

// App is every running copy of one program, shown as a single node.
type App struct {
	ID     string   `json:"id"`
	Title  string   `json:"title"`
	Path   string   `json:"path,omitempty"`
	Kind   string   `json:"kind"` // app, background, windows
	Pids   []uint32 `json:"pids"`
	Mem    uint64   `json:"mem"`
	CPU    float64  `json:"cpu"`
	IO     float64  `json:"io"`
	GPU    float64  `json:"gpu"`
	GMem   uint64   `json:"gmem"`
	Thr    uint32   `json:"thr"`
	Start  int64    `json:"start"`
	Parent string   `json:"parent,omitempty"`
	Window bool     `json:"window,omitempty"`
	Focus  bool     `json:"focus,omitempty"`
}

type prevProc struct {
	start, cpu int64
	io         uint64
}
type procInfo struct {
	start       int64
	path, title string
}

type procCollector struct {
	prev   map[uint32]prevProc
	info   map[uint32]procInfo
	titles map[string]string
	last   time.Time
	snap   procs.Snapshot
	cores  int
}

func (c *procCollector) read() []proc {
	var out []proc
	for _, p := range c.snap.Read() {
		out = append(out, proc{pid: p.PID, ppid: p.Parent, name: p.Name, mem: p.Mem, cpu100ns: p.CPU, start: p.Start, io: p.Moved, threads: p.Threads, session: p.Session})
	}
	return out
}

// volumes maps \Device\HarddiskVolumeN to its drive letter.
var volumes = sync.OnceValue(func() map[string]string {
	m := map[string]string{}
	for c := 'A'; c <= 'Z'; c++ {
		if d := dosDevice(string(c)); d != "" {
			m[strings.ToLower(d)] = string(c) + ":"
		}
	}
	return m
})

func dosDevice(letter string) string {
	b := make([]uint16, 512)
	if n, err := windows.QueryDosDevice(u16(letter+":"), &b[0], 512); err != nil || n == 0 {
		return ""
	}
	return windows.UTF16ToString(b)
}

// ntPath names the program behind a process we may not open, such as another user's service.
func ntPath(pid uint32) string {
	name := make([]uint16, 1024)
	q := struct {
		pid      uintptr
		len, max uint16
		buf      *uint16
	}{uintptr(pid), 0, 2048, &name[0]}
	var n uint32
	if windows.NtQuerySystemInformation(88, unsafe.Pointer(&q), uint32(unsafe.Sizeof(q)), &n) != nil {
		return ""
	}
	s := windows.UTF16ToString(name[:q.len/2])
	i := strings.Index(strings.TrimPrefix(s, `\Device\`), `\`)
	if i < 0 || !strings.HasPrefix(s, `\Device\`) {
		return ""
	}
	i += len(`\Device\`)
	if l := volumes()[strings.ToLower(s[:i])]; l != "" {
		return l + s[i:]
	}
	return ""
}

func exePath(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ntPath(pid)
	}
	defer windows.CloseHandle(h)
	b := make([]uint16, 1024)
	n := uint32(len(b))
	if windows.QueryFullProcessImageName(h, 0, &b[0], &n) != nil {
		return ""
	}
	return windows.UTF16ToString(b[:n])
}

func fileTitle(path string) string {
	n, err := windows.GetFileVersionInfoSize(path, nil)
	if err != nil || n == 0 {
		return ""
	}
	b := make([]byte, n)
	if windows.GetFileVersionInfo(path, 0, n, unsafe.Pointer(&b[0])) != nil {
		return ""
	}
	var tr *[2]uint16
	var l uint32
	if windows.VerQueryValue(unsafe.Pointer(&b[0]), `\VarFileInfo\Translation`, unsafe.Pointer(&tr), &l) != nil || l < 4 {
		return ""
	}
	hex := func(v uint16) string {
		const d = "0123456789abcdef"
		return string([]byte{d[v>>12], d[v>>8&15], d[v>>4&15], d[v&15]})
	}
	var s *uint16
	if windows.VerQueryValue(unsafe.Pointer(&b[0]), `\StringFileInfo\`+hex(tr[0])+hex(tr[1])+`\FileDescription`, unsafe.Pointer(&s), &l) != nil || l == 0 {
		return ""
	}
	return strings.TrimSpace(windows.UTF16ToString(unsafe.Slice(s, l)))
}

var enumCB = windows.NewCallback(func(h windows.HWND, m *map[uint32]bool) uintptr {
	if windows.IsWindowVisible(h) {
		var cloaked uint32
		windows.DwmGetWindowAttribute(h, 14, unsafe.Pointer(&cloaked), 4)
		if n, _ := call(user32.NewProc("GetWindowTextLengthW"), uintptr(h)); cloaked == 0 && n > 0 {
			var pid uint32
			windows.GetWindowThreadProcessId(h, &pid)
			(*m)[pid] = true
		}
	}
	return 1
})

func windowPids() map[uint32]bool {
	m := map[uint32]bool{}
	windows.EnumWindows(enumCB, unsafe.Pointer(&m))
	return m
}

func appID(name string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSuffix(name, ".exe"), ".EXE"))
}

func (c *procCollector) apps(gpu map[uint32]float64, gmem map[uint32]uint64) ([]*App, map[uint32]string) {
	ps := c.read()
	now := time.Now()
	dt := now.Sub(c.last).Seconds()
	first := c.last.IsZero()
	c.last = now
	if c.info == nil {
		c.info, c.titles = map[uint32]procInfo{}, map[string]string{}
	}
	wins := windowPids()
	var focus uint32
	windows.GetWindowThreadProcessId(windows.GetForegroundWindow(), &focus)
	winDir := strings.ToLower(windowsDir())

	prev, info := make(map[uint32]prevProc, len(ps)), make(map[uint32]procInfo, len(ps))
	owner, started := make(map[uint32]string, len(ps)), make(map[uint32]int64, len(ps))
	groups := map[string]*App{}
	for i := range ps {
		p := &ps[i]
		in, ok := c.info[p.pid]
		if !ok || in.start != p.start {
			in = procInfo{start: p.start, path: exePath(p.pid)}
			if in.path != "" {
				t, seen := c.titles[in.path]
				if !seen {
					t = fileTitle(in.path)
					c.titles[in.path] = t
				}
				in.title = t
			}
		}
		info[p.pid] = in
		id := appID(p.name)
		if id == "" {
			id = "system"
		}
		owner[p.pid], started[p.pid] = id, p.start
		g := groups[id]
		if g == nil {
			g = &App{ID: id, Title: strings.TrimSuffix(p.name, ".exe"), Start: p.start}
			groups[id] = g
		}
		if g.Path == "" && in.path != "" {
			g.Path = in.path
			if in.title != "" {
				g.Title = in.title
			}
		}
		g.Pids = append(g.Pids, p.pid)
		g.Mem += p.mem
		g.Thr += p.threads
		g.Start = min(g.Start, p.start)
		g.GPU += gpu[p.pid]
		g.GMem += gmem[p.pid]
		g.Window = g.Window || wins[p.pid]
		g.Focus = g.Focus || p.pid == focus
		if o, ok := c.prev[p.pid]; ok && o.start == p.start && !first && dt > 0 {
			g.CPU += float64(p.cpu100ns-o.cpu) / 1e7 / dt / float64(c.cores) * 100
			if p.io >= o.io {
				g.IO += float64(p.io-o.io) / dt
			}
		}
		prev[p.pid] = prevProc{p.start, p.cpu100ns, p.io}
	}
	c.prev, c.info = prev, info

	votes := map[string]map[string]int{}
	for i := range ps {
		p := &ps[i]
		par, ok := owner[p.ppid]
		// A parent that started later is a reused id, not the real parent.
		if !ok || par == owner[p.pid] || started[p.ppid] > p.start {
			continue
		}
		if votes[owner[p.pid]] == nil {
			votes[owner[p.pid]] = map[string]int{}
		}
		votes[owner[p.pid]][par]++
	}
	out := make([]*App, 0, len(groups))
	for id, g := range groups {
		best := 0
		for par, n := range votes[id] {
			if n > best || n == best && par < g.Parent {
				best, g.Parent = n, par
			}
		}
		lp := strings.ToLower(g.Path)
		switch {
		case lp == "" || strings.HasPrefix(lp, winDir) || strings.Contains(lp, `\windowsapps\microsoftwindows.`) || strings.Contains(lp, `\windows defender\`):
			g.Kind = "windows"
		case g.Window:
			g.Kind = "app"
		default:
			g.Kind = "background"
		}
		if id == "explorer" && g.Window {
			g.Title = "File Explorer"
		}
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, owner
}

func windowsDir() string {
	d, err := windows.GetSystemWindowsDirectory()
	if err != nil {
		return `C:\Windows`
	}
	return filepath.Clean(d)
}

// Conn is one program's connections of one kind through one adapter.
type Conn struct {
	App   string   `json:"app"`
	To    string   `json:"to"` // internet, lan, tailnet, or app:<id> for another program on this PC
	Via   string   `json:"via,omitempty"`
	N     int      `json:"n"`
	Hosts []string `json:"hosts,omitempty"`
}
type Listen struct {
	App  string `json:"app"`
	Port uint16 `json:"port"`
	Open bool   `json:"open"` // reachable from other machines, not only this PC
}

type sock struct {
	local, remote net.IP
	lp, rp        uint16
	state, pid    uint32
}

func tcpTable() (out []sock) {
	for _, fam := range []uintptr{2, 23} {
		size := uint32(1 << 16)
		var b []byte
		for i := 0; i < 5; i++ {
			b = make([]byte, size)
			r, ok := call(iphlp.NewProc("GetExtendedTcpTable"), ptr(&b[0]), ptr(&size), 0, fam, 5, 0)
			if !ok {
				return
			}
			if r == 0 {
				break
			}
			b = nil
			size += 4096
		}
		if b == nil {
			continue
		}
		port := func(o int) uint16 { return binary.BigEndian.Uint16(b[o:]) }
		ip := func(o, n int) net.IP { return append(net.IP(nil), b[o:o+n]...) }
		n := int(at[uint32](b, 0))
		for i := 0; i < n; i++ {
			if fam == 2 {
				o := 4 + i*24
				if o+24 > len(b) {
					break
				}
				out = append(out, sock{ip(o+4, 4), ip(o+12, 4), port(o + 8), port(o + 16), at[uint32](b, o), at[uint32](b, o+20)})
			} else {
				o := 4 + i*56
				if o+56 > len(b) {
					break
				}
				out = append(out, sock{ip(o, 16), ip(o+24, 16), port(o + 20), port(o + 44), at[uint32](b, o+48), at[uint32](b, o+52)})
			}
		}
	}
	return
}

var tailnet = net.IPNet{IP: net.IP{100, 64, 0, 0}, Mask: net.CIDRMask(10, 32)}
var tailnet6 = net.IPNet{IP: net.ParseIP("fd7a:115c:a1e0::"), Mask: net.CIDRMask(48, 128)}

func isTailnet(ip net.IP) bool { return tailnet.Contains(ip) || tailnet6.Contains(ip) }

func connections(owner map[uint32]string, nets []Net) ([]Conn, []Listen) {
	socks := tcpTable()
	via := map[string]string{}
	for _, n := range nets {
		for _, a := range n.Addrs {
			via[a] = n.ID
		}
	}
	listen := map[uint16]string{}
	seen := map[Listen]bool{}
	var ls []Listen
	for _, s := range socks {
		if s.state == 2 && owner[s.pid] != "" {
			listen[s.lp] = owner[s.pid]
			l := Listen{owner[s.pid], s.lp, !s.local.IsLoopback()}
			if !seen[l] {
				seen[l] = true
				ls = append(ls, l)
			}
		}
	}
	m := map[[3]string]*Conn{}
	hosts := map[[3]string]map[string]bool{}
	for _, s := range socks {
		a := owner[s.pid]
		if s.state != 5 || a == "" {
			continue
		}
		var to, v string
		switch {
		case s.remote.IsLoopback() || s.remote.Equal(s.local):
			peer := listen[s.rp]
			if peer == "" || peer == a {
				continue
			}
			to = "app:" + peer
		case isTailnet(s.remote):
			to = "tailnet"
		case s.remote.IsPrivate() || s.remote.IsLinkLocalUnicast():
			to = "lan"
		default:
			to = "internet"
		}
		if !strings.HasPrefix(to, "app:") {
			v = via[s.local.String()]
		}
		k := [3]string{a, to, v}
		if m[k] == nil {
			m[k], hosts[k] = &Conn{App: a, To: to, Via: v}, map[string]bool{}
		}
		m[k].N++
		hosts[k][net.JoinHostPort(s.remote.String(), itoa(int(s.rp)))] = true
	}
	out := make([]Conn, 0, len(m))
	for k, c := range m {
		for h := range hosts[k] {
			c.Hosts = append(c.Hosts, h)
		}
		sort.Strings(c.Hosts)
		if len(c.Hosts) > 12 {
			c.Hosts = c.Hosts[:12]
		}
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		return a.App+a.To+a.Via < b.App+b.To+b.Via
	})
	sort.Slice(ls, func(i, j int) bool { return ls[i].App < ls[j].App || ls[i].App == ls[j].App && ls[i].Port < ls[j].Port })
	return out, ls
}
