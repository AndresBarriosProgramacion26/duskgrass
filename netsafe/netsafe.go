// Package netsafe closes three gaps Windows leaves open on a network: names looked up in the clear, and two old ways of
// finding computers by name that anyone nearby can answer. It keeps how each was and puts back only what it changed.
package netsafe

import (
	"encoding/json"
	"errors"
	"net/netip"
	"regexp"
	"slices"
	"strings"
)

// Item is one protection.
type Item struct{ ID, Title, Why, Lose string }

// List is what can be turned on, in the order it is shown.
var List = []Item{
	{"lookups", "Encrypt address lookups", "Sent to Cloudflare, so the network you are on can't read or change them", "A café or hotel sign-in page may not open, and names only your router knows stop working, until you put this back"},
	{"llmnr", "Stop asking the whole network for names", "Anyone on the same network can answer as that name (LLMNR)", "A very old device may have to be reached by its address"},
	{"netbios", "Turn off the old Windows name service", "The same trick, through NetBIOS", "A very old network drive may have to be reached by its address"},
}

// The servers lookups go to, and how Windows is told to reach them encrypted.
var servers = []string{"1.1.1.1", "1.0.0.1", "2606:4700:4700::1111", "2606:4700:4700::1001"}

// Script reads how this PC is set. It needs no administrator.
const Script = `$r = 'HKLM:\SYSTEM\CurrentControlSet\Services'
$doh = @(Get-DnsClientDohServerAddress -ErrorAction SilentlyContinue)
[pscustomobject]@{
encryption = [bool](Get-Command Set-DnsClientDohServerAddress -ErrorAction SilentlyContinue)
upgraded = @($doh | Where-Object { $_.AutoUpgrade } | ForEach-Object { [string]$_.ServerAddress })
llmnr = [string](Get-ItemProperty 'HKLM:\SOFTWARE\Policies\Microsoft\Windows NT\DNSClient' -ErrorAction SilentlyContinue).EnableMulticast
cards = @(Get-NetAdapter -Physical | ForEach-Object { $g = [string]$_.InterfaceGuid; [pscustomobject]@{id = $g
dns = (@('Tcpip','Tcpip6' | ForEach-Object { [string](Get-ItemProperty "$r\$_\Parameters\Interfaces\$g" -ErrorAction SilentlyContinue).NameServer }) | Where-Object { $_ }) -join ','

netbios = [string](Get-ItemProperty "$r\NetBT\Parameters\Interfaces\Tcpip_$g" -ErrorAction SilentlyContinue).NetbiosOptions } })
} | ConvertTo-Json -Compress -Depth 4`

// Card is one network card. DNS is what was typed in for it, empty when the network hands it out.
type Card struct {
	ID      string `json:"id"`
	DNS     string `json:"dns"`
	NetBIOS string `json:"netbios"`
}

// State is what Windows said when Script ran.
type State struct {
	Encryption bool     `json:"encryption"` // this Windows can encrypt lookups
	Upgraded   []string `json:"upgraded"`
	LLMNR      string   `json:"llmnr"`
	Cards      []Card   `json:"cards"`
}

var guid = regexp.MustCompile(`^\{[0-9A-Fa-f-]{36}\}$`)

// Read reads what Script wrote. A card with an odd name is left out, because its name goes into a script.
func Read(out string) (s State, err error) {
	if json.Unmarshal([]byte(strings.TrimSpace(out)), &s) != nil || len(s.Cards) == 0 {
		return s, errors.New("Windows did not say how its network is set")
	}
	s.Cards = slices.DeleteFunc(s.Cards, func(c Card) bool { return !guid.MatchString(c.ID) })
	return s, nil
}

// addresses splits a typed-in DNS list. ok is false if anything in it is not an address.
func addresses(list string) (l []string, ok bool) {
	for _, a := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == ' ' }) {
		if _, err := netip.ParseAddr(a); err != nil {
			return nil, false
		}
		l = append(l, a)
	}
	return l, true
}

func ours(dns string) bool {
	l, ok := addresses(dns)
	return ok && len(l) > 0 && !slices.ContainsFunc(l, func(a string) bool { return !slices.Contains(servers, a) })
}

func (s State) encrypted(c Card) bool {
	l, _ := addresses(c.DNS)
	return ours(c.DNS) && !slices.ContainsFunc(l, func(a string) bool { return !slices.Contains(s.Upgraded, a) })
}

// Can says whether this Windows is able to do i at all.
func (s State) Can(i Item) bool { return i.ID != "lookups" || s.Encryption }

// On says whether i protects now, on every card.
func (s State) On(i Item) bool {
	switch i.ID {
	case "llmnr":
		return s.LLMNR == "0"
	case "lookups":
		return !slices.ContainsFunc(s.Cards, func(c Card) bool { return !s.encrypted(c) })
	}
	return !slices.ContainsFunc(s.Cards, func(c Card) bool { return c.NetBIOS != "2" })
}

// Missing is what is not on yet.
func (s State) Missing() (l []Item) {
	for _, i := range List {
		if s.Can(i) && !s.On(i) {
			l = append(l, i)
		}
	}
	return l
}

const (
	policy = `'HKLM:\SOFTWARE\Policies\Microsoft\Windows NT\DNSClient'`
	each   = `Get-NetAdapter -Physical | Where-Object InterfaceGuid -eq '`
)

func netbios(id, v string) string {
	return `Set-ItemProperty 'HKLM:\SYSTEM\CurrentControlSet\Services\NetBT\Parameters\Interfaces\Tcpip_` + id + `' NetbiosOptions ` + v + ` -Type DWord`
}

func lookups(id string, l []string) string {
	how := "-ResetServerAddresses"
	if len(l) > 0 {
		how = "-ServerAddresses " + strings.Join(l, ",")
	}
	return each + id + `' | Set-DnsClientServerAddress ` + how
}

// TurnOn gives the script that turns l on, and how each thing it touches was.
func (s State) TurnOn(l []Item) (script string, was map[string]string) {
	was = map[string]string{}
	var b []string
	for _, i := range l {
		switch i.ID {
		case "llmnr":
			was["llmnr"] = s.LLMNR
			b = append(b, `New-Item `+policy+` -ErrorAction SilentlyContinue | Out-Null`, `Set-ItemProperty `+policy+` EnableMulticast 0 -Type DWord`)
		case "lookups":
			// fallback stays allowed, so a network that blocks encrypted lookups still has working internet
			for _, a := range servers {
				b = append(b, `Set-DnsClientDohServerAddress -ServerAddress `+a+` -AutoUpgrade $true -AllowFallbackToUdp $true`)
			}
			for _, c := range s.Cards {
				if _, ok := addresses(c.DNS); ok && !s.encrypted(c) {
					was["lookups "+c.ID] = c.DNS
					b = append(b, lookups(c.ID, servers))
				}
			}
		case "netbios":
			for _, c := range s.Cards {
				if c.NetBIOS != "2" {
					was["netbios "+c.ID] = c.NetBIOS
					b = append(b, netbios(c.ID, "2"))
				}
			}
		}
	}
	return strings.Join(b, "; "), was
}

// PutBack gives the script that undoes what was noted in was, and what it undoes. What was changed since is left alone.
func (s State) PutBack(was map[string]string) (script string, l []Item) {
	var b []string
	if v, noted := was["llmnr"]; noted && s.LLMNR == "0" && v != "0" {
		if v == "1" {
			b = append(b, `Set-ItemProperty `+policy+` EnableMulticast 1 -Type DWord`)
		} else {
			b = append(b, `Remove-ItemProperty `+policy+` EnableMulticast`)
		}
		l = append(l, List[1])
	}
	did := map[string]bool{}
	for _, c := range s.Cards {
		if v, noted := was["lookups "+c.ID]; noted && ours(c.DNS) {
			if a, ok := addresses(v); ok {
				b = append(b, lookups(c.ID, a))
				did["lookups"] = true
			}
		}
		if v, noted := was["netbios "+c.ID]; noted && c.NetBIOS == "2" {
			if v != "1" {
				v = "0" // Windows' own default
			}
			b = append(b, netbios(c.ID, v))
			did["netbios"] = true
		}
	}
	if did["lookups"] {
		for _, a := range servers {
			b = append(b, `Set-DnsClientDohServerAddress -ServerAddress `+a+` -AutoUpgrade $false -AllowFallbackToUdp $false`)
		}
	}
	for _, i := range List {
		if did[i.ID] {
			l = append(l, i)
		}
	}
	return strings.Join(b, "; "), l
}
