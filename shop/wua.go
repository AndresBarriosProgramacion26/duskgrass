package shop

// What Windows Update says is waiting. The search is Windows' own (its update agent), so nothing else decides what is safe to install.

import (
	"cmp"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
)

// Waiting is one update Windows has not installed yet.
type Waiting struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`  // security, driver or other
	Extra  bool   `json:"extra"` // Windows installs it only when asked to
	Size   int64  `json:"size"`
	Reboot bool   `json:"reboot"`
	ID     string `json:"id"`   // what Windows calls it, to install exactly this one
	Back   string `json:"back"` // whether there is a way back, in words
	Grave  bool   `json:"-"`    // there is none
	Eula   bool   `json:"-"`    // a yes also accepts its terms
}

// WindowsUpdates is the answer of one search.
type WindowsUpdates struct {
	Last    string    `json:"last"` // the day something was last installed, or nothing
	Waiting []Waiting `json:"waiting"`
}

// Windows names its kinds by number, which is the same in every language.
var securityKinds = []string{
	"0fa1201d-4330-4fa8-8ae9-b877473b6441", // security updates
	"e0789628-ce08-4437-be74-2495b842f43b", // definition updates, for the virus scanner
}

var definitionKinds = []string{"e0789628-ce08-4437-be74-2495b842f43b"}

// Windows reads the lines the search script prints. Security comes first, then drivers.
func Windows(out string) (WindowsUpdates, error) {
	var a struct {
		Last    string `json:"last"`
		Waiting []struct {
			Title  string   `json:"title"`
			Type   int      `json:"type"` // 1 software, 2 driver
			Kinds  []string `json:"kinds"`
			Extra  bool     `json:"extra"`
			Size   int64    `json:"size"`
			Reboot bool     `json:"reboot"`
			ID     string   `json:"id"`
			Class  string   `json:"class"` // of a driver, such as Display or Firmware
			Undo   bool     `json:"undo"`  // Windows says it can take it off again
			Eula   bool     `json:"eula"`  // its terms are not accepted yet
		} `json:"waiting"`
	}
	u := WindowsUpdates{Waiting: []Waiting{}}
	i := strings.IndexByte(out, '{')
	if i < 0 || json.Unmarshal([]byte(strings.TrimSpace(out[i:])), &a) != nil {
		return u, errors.New("Windows Update could not be asked. The PC may be offline")
	}
	u.Last = a.Last
	for _, w := range a.Waiting {
		x := Waiting{Name: w.Title, Kind: "other", Extra: w.Extra, Size: w.Size, Reboot: w.Reboot, ID: w.ID, Eula: w.Eula}
		has := func(of []string) bool {
			return slices.ContainsFunc(w.Kinds, func(k string) bool { return slices.Contains(of, strings.ToLower(k)) })
		}
		switch {
		case w.Type == 2 && strings.EqualFold(w.Class, "Firmware"):
			x.Kind, x.ID, x.Back = "firmware", "", "Shown only: firmware is not installed from Duskgrass"
		case w.Type == 2:
			x.Kind = "driver"
		case has(securityKinds):
			x.Kind = "security"
		}
		switch {
		case x.Kind == "firmware" || x.Kind == "driver": // a driver's way back depends on this PC, and is said when it is asked for
		case has(definitionKinds):
			x.Back, x.Grave = "There is no way back, and the next one replaces it", true
		case w.Undo:
			x.Back = "Windows can take it off again, under Update history"
		default:
			x.Back, x.Grave = "Windows does not promise a way to take this one off again", true
		}
		u.Waiting = append(u.Waiting, x)
	}
	order := map[string]int{"security": 0, "driver": 1, "other": 2, "firmware": 3}
	slices.SortStableFunc(u.Waiting, func(a, b Waiting) int { return cmp.Compare(order[a.Kind], order[b.Kind]) })
	return u, nil
}

var updateID = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

// What the install script ends with.
const (
	Installed    = 0
	Gone         = 4 // Windows no longer offers it
	NoWayBack    = 5 // no restore point could be made, so nothing was installed
	NoDownload   = 6
	NotInstalled = 7
	Restart      = 10 // installed, and in place after a restart
)

// Install writes the script that installs one update, the one the person said yes to. restore makes a restore point first, and
// installs nothing if that fails. The script runs with administrator rights, so only Windows' own kind of ID gets into it.
func Install(id string, restore bool) (string, error) {
	if !updateID.MatchString(id) {
		return "", errors.New("That update is not one Windows offered")
	}
	point := ""
	if restore {
		point = `try{Checkpoint-Computer -Description 'Before a Duskgrass update' -RestorePointType DEVICE_DRIVER_INSTALL -WarningAction SilentlyContinue}catch{exit 5}
`
	}
	return `$ErrorActionPreference='Stop'
$s=New-Object -ComObject Microsoft.Update.Session
$c=New-Object -ComObject Microsoft.Update.UpdateColl
foreach($u in $s.CreateUpdateSearcher().Search('IsInstalled=0 and IsHidden=0').Updates){if($u.Identity.UpdateID -eq '` + id + `' -and $u.DriverClass -ne 'Firmware'){if(-not $u.EulaAccepted){$u.AcceptEula()};[void]$c.Add($u)}}
if($c.Count -eq 0){exit 4}
` + point + `$d=$s.CreateUpdateDownloader();$d.Updates=$c
if($d.Download().ResultCode -ne 2){exit 6}
$i=$s.CreateUpdateInstaller();$i.Updates=$c;$r=$i.Install()
if($r.ResultCode -ne 2){exit 7}
if($r.RebootRequired){exit 10}
exit 0`, nil
}

// Installation says how an install ended, from the script's number.
func Installation(name string, code uint32) (string, error) {
	switch code {
	case Installed:
		return name + " is installed", nil
	case Restart:
		return name + " is installed. Restart the PC when it suits you", nil
	case Gone:
		return "", errors.New(name + " is no longer offered by Windows. Nothing was installed")
	case NoWayBack:
		return "", errors.New("No restore point could be made, so " + name + " was not installed")
	case NoDownload:
		return "", errors.New(name + " could not be downloaded")
	}
	return "", errors.New("Windows could not install " + name + ". Update history says why")
}
