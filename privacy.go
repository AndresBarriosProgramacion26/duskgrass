//go:build windows

package main

import (
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

/* How private this PC is right now. It only reads, needs no administrator rights, and says "unknown"
   when Windows gives no clear answer. It never reads history, cookies or saved sign-ins. */

type Check struct {
	Where  string `json:"where"` // net or pc
	Name   string `json:"name"`
	Value  string `json:"value"`
	Status string `json:"status"` // ok, needs_you, or empty when it is neither good nor bad
}
type Privacy struct {
	Line  string `json:"line"`
	Needs string `json:"needs"`
	VPN   bool   `json:"vpn"`
}

const unknown = "Unknown"

func privacy() (out []Check, sum Privacy) {
	add := func(where, name, value, status string) { out = append(out, Check{where, name, value, status}) }
	conn, dns := route()
	sum.VPN = conn.vpn
	add("net", "Connection", conn.text, "")
	add("net", "Who looks up addresses", dns, "")
	if _, err := os.Stat(filepath.Join(os.Getenv("APPDATA"), "zen")); err == nil { // only for someone who has that browser
		lookup, block := zen()
		add("net", "Zen's private address lookup", lookup, "")
		add("net", "Zen's tracker blocking", block, "")
	}

	bad := []string{}
	for _, p := range []struct {
		id   uintptr
		name string
	}{{4, "Antivirus"}, {1, "Firewall"}} {
		v, st := health(p.id)
		add("pc", p.name, v, st)
		if st == "needs_you" {
			bad = append(bad, p.name)
		}
	}
	if v, st := changeWarnings(); v != unknown {
		add("pc", "Change warnings", v, st)
		if st == "needs_you" {
			bad = append(bad, "Change warnings")
		}
	}
	add("pc", "Remote Desktop", remoteDesktop(), "")
	add("pc", "Secure Boot", flag(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\SecureBoot\State`, "UEFISecureBootEnabled"), "")
	add("pc", "Memory integrity", memoryIntegrity(), "")

	sum.Line = "Not on a VPN"
	if conn.vpn {
		sum.Line = "On a VPN"
	} else if conn.text == unknown {
		sum.Line = "Connection unknown"
	}
	if len(bad) > 0 {
		sum.Needs = "Check your " + strings.ToLower(strings.Join(bad, " and "))
	}
	return
}

type connection struct {
	text string
	vpn  bool
}

var vpnRe = regexp.MustCompile(`(?i)wireguard|openvpn|tap-windows|wintun|nordlynx|proton|mullvad|expressvpn|surfshark|windscribe|cloudflare warp|\bvpn\b`)

// route finds the adapter that internet traffic leaves by. Nothing is sent to find it.
func route() (connection, string) {
	var index uint32
	if windows.GetBestInterfaceEx(&windows.SockaddrInet4{Addr: [4]byte{1, 1, 1, 1}}, &index) != nil {
		return connection{text: "Offline"}, unknown
	}
	size := uint32(32 << 10)
	var b []byte
	for i := 0; ; i++ {
		b = make([]byte, size)
		err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, windows.GAA_FLAG_SKIP_ANYCAST|windows.GAA_FLAG_SKIP_MULTICAST, 0, (*windows.IpAdapterAddresses)(unsafe.Pointer(&b[0])), &size)
		if err == nil {
			break
		}
		if i > 3 {
			return connection{text: unknown}, unknown
		}
	}
	for a := (*windows.IpAdapterAddresses)(unsafe.Pointer(&b[0])); a != nil; a = a.Next {
		if a.IfIndex != index {
			continue
		}
		name, about := windows.UTF16PtrToString(a.FriendlyName), windows.UTF16PtrToString(a.Description)
		c := connection{text: "Straight to the internet, no VPN"}
		if strings.Contains(strings.ToLower(name+about), "tailscale") { // it only carries everything through an exit node
			c = connection{"Through your own Tailscale exit node", true}
		} else if vpnRe.MatchString(name + " " + about) {
			c = connection{"Through a VPN, " + name, true}
		}
		seen := []string{}
		for d := a.FirstDnsServerAddress; d != nil; d = d.Next {
			if ip := d.Address.IP(); ip != nil {
				if n := resolver(ip); len(seen) == 0 || seen[len(seen)-1] != n {
					seen = append(seen, n)
				}
			}
		}
		if len(seen) == 0 {
			return c, unknown
		}
		return c, strings.Join(seen, ", then ")
	}
	return connection{text: unknown}, unknown
}

func resolver(ip net.IP) string {
	a, ok := netip.AddrFromSlice(ip)
	if !ok {
		return unknown
	}
	a = a.Unmap()
	switch s := a.String(); {
	case strings.HasPrefix(s, "1.1.1.") || strings.HasPrefix(s, "1.0.0.") || strings.HasPrefix(s, "2606:4700:4700:"):
		return "Cloudflare"
	case s == "9.9.9.9" || s == "149.112.112.112" || strings.HasPrefix(s, "2620:fe::"):
		return "Quad9"
	case s == "8.8.8.8" || s == "8.8.4.4" || strings.HasPrefix(s, "2001:4860:4860:"):
		return "Google"
	case s == "100.100.100.100":
		return "Tailscale"
	case a.IsPrivate() || a.IsLinkLocalUnicast():
		return "Your router, usually your internet provider"
	case a.IsLoopback():
		return "A program on this PC"
	}
	return "Your internet provider or another service"
}

// zen reads two lines of Zen's settings file and nothing else from its profile.
func zen() (lookup, block string) {
	dir := filepath.Join(os.Getenv("APPDATA"), "zen")
	var prof string
	for _, l := range strings.Split(string(small(filepath.Join(dir, "installs.ini"))), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), "Default="); ok {
			prof = filepath.Join(dir, filepath.FromSlash(v))
		}
	}
	f, err := os.ReadFile(filepath.Join(prof, "prefs.js"))
	if prof == "" || err != nil {
		return unknown, unknown
	}
	pref := func(name string) string {
		m := regexp.MustCompile(`(?m)^user_pref\("` + regexp.QuoteMeta(name) + `", "?([\w-]+)"?\);`).FindSubmatch(f)
		if m == nil {
			return ""
		}
		return string(m[1])
	}
	lookup = map[string]string{"": "Zen's own default", "0": "Zen's own default", "2": "On, with the normal one as a fallback", "3": "Always on", "5": "Off"}[pref("network.trr.mode")]
	block = map[string]string{"": "Standard", "standard": "Standard", "strict": "Strict", "custom": "Custom"}[pref("browser.contentblocking.category")]
	if lookup == "" {
		lookup = unknown
	}
	if block == "" {
		block = unknown
	}
	return
}

// health asks Windows' own security centre, which also knows about other makers' programs.
func health(provider uintptr) (string, string) {
	var v uint32
	r, ok := call(wscDLL.NewProc("WscGetSecurityProviderHealth"), provider, uintptr(unsafe.Pointer(&v)))
	if !ok || r != 0 {
		return unknown, ""
	}
	switch v {
	case 0:
		return "On", "ok"
	case 2:
		return "Off or out of date", "needs_you"
	case 3:
		return "Paused", "needs_you"
	}
	return unknown, ""
}

func flag(k registry.Key, path, name string) string {
	h, err := registry.OpenKey(k, path, registry.QUERY_VALUE)
	if err != nil {
		return unknown
	}
	defer h.Close()
	v, _, err := h.GetIntegerValue(name)
	if err != nil {
		return unknown
	}
	return onOff(v == 1)
}
func onOff(b bool) string {
	if b {
		return "On"
	}
	return "Off"
}

// changeWarnings says whether Windows still asks before a program changes the PC. It is one of the few things that stands
// between a bad download and the whole machine.
func changeWarnings() (string, string) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System`, registry.QUERY_VALUE)
	if err != nil {
		return unknown, ""
	}
	defer k.Close()
	on, _, err := k.GetIntegerValue("EnableLUA")
	admin, _, err2 := k.GetIntegerValue("ConsentPromptBehaviorAdmin")
	switch {
	case err != nil || err2 != nil:
		return unknown, ""
	case on == 0 || admin == 0:
		return "Off: programs can change the PC without asking", "needs_you"
	}
	return "On", "ok"
}

// remoteDesktop says whether somebody with a sign-in can use this PC from another one.
func remoteDesktop() string {
	h, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Terminal Server`, registry.QUERY_VALUE)
	if err != nil {
		return unknown
	}
	defer h.Close()
	v, _, err := h.GetIntegerValue("fDenyTSConnections")
	if err != nil {
		return unknown
	}
	return onOff(v == 0)
}

// memoryIntegrity asks what is running now, not what is set for the next start.
func memoryIntegrity() string {
	q := struct{ size, options uint32 }{size: 8}
	if windows.NtQuerySystemInformation(103, unsafe.Pointer(&q), 8, nil) != nil {
		return unknown
	}
	return onOff(q.options&0x400 != 0)
}
