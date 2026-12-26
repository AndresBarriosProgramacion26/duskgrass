// Package netcheck turns readings of this PC's network into plain answers, and tries whether another machine can be
// reached. It changes nothing.
package netcheck

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Script takes the readings. It needs no administrator. It pings the router and 1.1.1.1 and only reads otherwise; who
// is on the network comes from what Windows already heard, so nothing on the network is scanned.
const Script = `$ErrorActionPreference = 'SilentlyContinue'
$r = Get-NetRoute -DestinationPrefix '0.0.0.0/0' | Sort-Object { $_.RouteMetric + (Get-NetIPInterface -InterfaceIndex $_.ifIndex -AddressFamily IPv4).InterfaceMetric } | Select-Object -First 1
if (-not $r) { '{"connected":false}'; return }
$i = $r.ifIndex
$a = Get-NetAdapter -InterfaceIndex $i
function Pings($to) { $p = New-Object System.Net.NetworkInformation.Ping; 1..20 | ForEach-Object { $x = $null; try { $x = $p.Send($to, 1000) } catch {}; if ($x.Status -eq 'Success') { [int]$x.RoundtripTime } else { -1 } } }
$one = Get-NetAdapterStatistics -Name $a.Name; $clock = [Diagnostics.Stopwatch]::StartNew()
$router = @(Pings $r.NextHop); $net = @(Pings '1.1.1.1')
Start-Sleep -Milliseconds ([Math]::Max(0, 1000 - $clock.ElapsedMilliseconds))
$two = Get-NetAdapterStatistics -Name $a.Name; $s = $clock.Elapsed.TotalSeconds
$busy = @(Get-NetTCPConnection -State Established | Where-Object { $_.RemoteAddress -notmatch '^(127\.|::1)' } | Group-Object OwningProcess | Sort-Object Count -Descending | Select-Object -First 6 | ForEach-Object { [pscustomobject]@{name = [string](Get-Process -Id $_.Name).ProcessName; count = $_.Count} })
$near = @(Get-NetNeighbor -InterfaceIndex $i -AddressFamily IPv4 | Where-Object { $_.State -in 'Reachable','Stale','Delay','Probe' -and $_.IPAddress -notmatch '^(22[4-9]|23\d)\.|\.255$' } | Select-Object -First 30 | ForEach-Object { $t = [Net.Dns]::GetHostEntryAsync($_.IPAddress); $n = ''; try { if ($t.Wait(300)) { $n = $t.Result.HostName } } catch {}; [pscustomobject]@{address = $_.IPAddress; name = $n; router = $_.IPAddress -eq $r.NextHop} })
$c = Get-NetConnectionProfile -InterfaceIndex $i
[pscustomobject]@{connected = $true
wifi = [string]$a.PhysicalMediaType -match '802\.11'
router = $router; internet = $net
down = [long](($two.ReceivedBytes - $one.ReceivedBytes) / $s); up = [long](($two.SentBytes - $one.SentBytes) / $s)
drops = @(Get-WinEvent -FilterHashtable @{LogName = 'Microsoft-Windows-WLAN-AutoConfig/Operational'; Id = 8003; StartTime = (Get-Date).AddDays(-7)}).Count
public = [string]$c.NetworkCategory -eq 'Public'
firewall = [string](Get-NetFirewallProfile -Name ([string]$c.NetworkCategory -replace 'DomainAuthenticated','Domain')).Enabled
using = $busy; near = $near
} | ConvertTo-Json -Compress -Depth 4`

type Program struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type Device struct {
	Address string `json:"address"`
	Name    string `json:"name"`
	Router  bool   `json:"router"`
}

// Wifi is the link in use. Signal is 0 to 100, Auth Windows' number for how the network is locked.
type Wifi struct {
	Signal, Auth int
}

// Reading is what Script wrote. Wireless is filled in from Windows' Wi-Fi service, and is nil when it did not say.
type Reading struct {
	Connected bool      `json:"connected"`
	OnWifi    bool      `json:"wifi"`
	Router    []int     `json:"router"` // milliseconds, -1 for no answer
	Internet  []int     `json:"internet"`
	Down      int64     `json:"down"` // bytes a second
	Up        int64     `json:"up"`
	Drops     int       `json:"drops"`
	Public    bool      `json:"public"`
	Firewall  string    `json:"firewall"`
	Using     []Program `json:"using"`
	Near      []Device  `json:"near"`
	Wireless  *Wifi     `json:"-"`
}

// Read reads what Script wrote.
func Read(out string) (r Reading, err error) {
	if json.Unmarshal([]byte(strings.TrimSpace(out)), &r) != nil {
		return r, errors.New("Windows did not say how the network is doing")
	}
	return r, nil
}

// Line is one row of an answer.
type Line struct {
	Name string `json:"name"`
	Note string `json:"note"`
	Bad  bool   `json:"bad"`
}

// Report is the answers, and whether restarting the network card is worth offering.
type Report struct {
	Slow    []Line `json:"slow"`
	Safe    []Line `json:"safe"`
	Using   []Line `json:"using"`
	Near    []Line `json:"near"`
	Restart bool   `json:"restart"`
}

// pinged gives the average of the answers, how much they vary, and the percent lost.
func pinged(l []int) (avg, jitter, lost int) {
	var got []int
	for _, v := range l {
		if v >= 0 {
			got = append(got, v)
		}
	}
	if len(got) == 0 {
		return 0, 0, 100
	}
	sum, move := 0, 0
	for i, v := range got {
		sum += v
		if i > 0 {
			move += max(v-got[i-1], got[i-1]-v)
		}
	}
	return sum / len(got), move / max(len(got)-1, 1), (len(l) - len(got)) * 100 / len(l)
}

func rate(b int64) string {
	if b >= 1_000_000 {
		return fmt.Sprintf("%.1f MB a second", float64(b)/1e6)
	}
	return fmt.Sprintf("%d KB a second", b/1000)
}

// Explain answers from one reading.
func Explain(r Reading) (p Report) {
	say := func(l *[]Line, name, note string, bad bool) { *l = append(*l, Line{name, note, bad}) }
	if !r.Connected {
		say(&p.Slow, "Not connected", "This PC is on no network. Check the cable, or join a Wi-Fi", true)
		p.Restart = true
		return p
	}
	ra, rj, rl := pinged(r.Router)
	ia, ij, il := pinged(r.Internet)
	link := "the cable"
	if r.OnWifi {
		link = "the Wi-Fi"
	}
	switch {
	case il == 100 && rl == 100:
		say(&p.Slow, "Nothing answers", "Neither your router nor the internet. The trouble is on "+link+" or in the router", true)
		p.Restart = true
	case il == 100:
		say(&p.Slow, "No internet past your router", "The router answers. Restart it, or ask your provider", true)
	case rl < 100 && (rl >= 10 || ra > 20):
		say(&p.Slow, "The slow part is "+link+" to your router", fmt.Sprintf("%d ms, %d%% lost. Move closer or use a cable", ra, rl), true)
		p.Restart = true
	case il >= 5 || ia > 100 || ij > 30:
		say(&p.Slow, "The slow part is past your router", fmt.Sprintf("%d ms, varying by %d, %d%% lost. That is your provider or a busy line", ia, ij, il), true)
	default:
		say(&p.Slow, "Answers are quick right now", fmt.Sprintf("Internet %d ms, varying by %d. Download speed is not tested", ia, ij), false)
	}
	if rl < 100 {
		say(&p.Slow, "Your router", fmt.Sprintf("%d ms, varying by %d, %d%% lost", ra, rj, rl), false)
	}
	if r.Down+r.Up >= 1_000_000 {
		say(&p.Slow, "The line is in use", rate(r.Down)+" coming in, "+rate(r.Up)+" going out", true)
	}
	if w := r.Wireless; r.OnWifi && w != nil && w.Signal < 50 {
		say(&p.Slow, "Weak Wi-Fi signal", fmt.Sprintf("%d%%. Move closer to the router", w.Signal), true)
	}
	if r.Drops >= 3 {
		say(&p.Slow, fmt.Sprintf("Wi-Fi disconnected %d times in 7 days", r.Drops), "Sleep and switching networks count too. If it drops while you use it, update the Wi-Fi driver or use a cable", true)
		p.Restart = true
	}

	if r.OnWifi {
		switch w := r.Wireless; {
		case w == nil:
			say(&p.Safe, "Wi-Fi lock", "Windows did not say. Location access may be off", false)
		case w.Auth == 1:
			say(&p.Safe, "Open Wi-Fi", "Anyone nearby can watch what is not encrypted. Avoid passwords on plain pages", true)
		case w.Auth == 2 || w.Auth == 3 || w.Auth == 4:
			say(&p.Safe, "Old Wi-Fi lock", "It can be broken. Set the router to WPA2 or WPA3", true)
		case w.Auth >= 8 && w.Auth <= 11:
			say(&p.Safe, "Wi-Fi lock", "Newest kind", false)
		default:
			say(&p.Safe, "Wi-Fi lock", "Good", false)
		}
	} else {
		say(&p.Safe, "Cable", "Only what is plugged in can reach you this way", false)
	}
	if r.Public {
		say(&p.Safe, "Windows treats this network as public", "Other devices are not meant to see this PC", false)
	} else {
		say(&p.Safe, "Windows treats this network as private", "Devices on it can see this PC. Right for home, not for a café", false)
	}
	if r.Firewall == "False" {
		say(&p.Safe, "Firewall is off", "Turn it on in Windows Security", true)
	}

	say(&p.Using, "Now", rate(r.Down)+" in, "+rate(r.Up)+" out", false)
	for _, u := range r.Using {
		if u.Name != "" {
			note := fmt.Sprintf("%d open connections", u.Count)
			if u.Count == 1 {
				note = "1 open connection"
			}
			say(&p.Using, u.Name, note, false)
		}
	}
	for _, d := range r.Near {
		name, note := d.Name, d.Address
		if name == "" {
			name, note = d.Address, "No name given"
		}
		if d.Router {
			note = "Your router"
		}
		say(&p.Near, name, note, false)
	}
	return p
}
