package main

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"field/changes"
	"field/pcmap"

	"golang.org/x/sys/windows/registry"
)

// A setting that changed is shown with a button, and the yes writes exactly what was there before.
func TestAChangeIsPutBack(t *testing.T) {
	wasApart, wasNoted := apart, changesAreNoted
	apart, changesAreNoted = "-changes", func() bool { return true }
	const path, name = `Software\Microsoft\Windows\CurrentVersion\AdvertisingInfo`, "Enabled"
	set := func(v uint32) {
		k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
		if err != nil {
			t.Fatal(err)
		}
		defer k.Close()
		if err := k.SetDWordValue(name, v); err != nil {
			t.Fatal(err)
		}
	}
	read := func() uint64 {
		v, _ := regNumber(registry.CURRENT_USER, path, name)
		return v
	}
	defer func() {
		changes.Forget(changesPath())
		registry.DeleteKey(registry.CURRENT_USER, path)
		apart, changesAreNoted = wasApart, wasNoted
	}()
	changes.Forget(changesPath())
	look := func() []changeShown {
		l, err := changes.Look(changesPath(), time.Now(), standing("Setting"))
		if err != nil {
			t.Fatal(err)
		}
		return shownChanges(l)
	}
	set(0)
	look()
	set(1)
	l := look()
	i := slices.IndexFunc(l, func(c changeShown) bool { return c.Name == "Advertising ID" })
	if i < 0 || l[i].What != "Off → On" || l[i].Back != "Put it back" || l[i].Who != "Windows does not record who" {
		t.Fatalf("%+v", l)
	}
	q, run, err := changeBackPlan(nil, l[i].ID)
	if err != nil || q.Title != "Put Advertising ID back to Off?" {
		t.Fatal(q, err)
	}
	if read() != 1 {
		t.Fatal("changed before the yes")
	}
	if err := run(); err != nil || read() != 0 {
		t.Fatal(err, read())
	}
	l = shownChanges(changes.List(changesPath()))
	if l[0].What != "On → Off" || l[0].Who != byYou || l[1].Why == "" || l[1].Back != "" {
		t.Fatalf("%+v", l)
	}
	// the line is old by now: nothing is touched
	set(1)
	if _, _, err := changeBackPlan(nil, l[0].ID); err != errChangedSince {
		t.Fatal(err)
	}
}

// Every setting that claims it can be put back is read in a form that can be written.
func TestStoredSettings(t *testing.T) {
	for _, i := range pcmap.Standing("Setting") {
		if pcmap.CanPutBack(i.Key) && i.Back == "" {
			t.Error("no way to write", i.Key, "again")
		}
	}
}

func TestEverythingWatchedReads(t *testing.T) {
	kinds := map[string]int{}
	for _, i := range standing() {
		kinds[i.Kind]++
		if i.Key == "" || i.Name == "" || i.Value == "" {
			t.Errorf("%+v", i)
		}
	}
	t.Log(kinds)
}

func TestLookupAddresses(t *testing.T) {
	if got := addressesIn("1.1.1.1,9.9.9.9 ; rm -rf 2606:4700:4700::1111 x'y"); !slices.Equal(got, []string{"1.1.1.1", "9.9.9.9", "2606:4700:4700::1111"}) {
		t.Fatal(got)
	}
	if _, err := lookupScript("{x'; bad}", automatic); err == nil {
		t.Fatal("took a name that is no number")
	}
	s, err := lookupScript("{12345678-1234-1234-1234-123456789012}", automatic)
	if err != nil || filepath.Base(s) == "" {
		t.Fatal(s, err)
	}
}

// An update that gives a program a new number is one line, not one gone and one new.
func TestAnUpdateIsOneLine(t *testing.T) {
	now := time.Now()
	l := shownChanges([]changes.Change{
		{Seen: now, Kind: "Program", Name: "Example", To: "2.0", Key: "b"},
		{Seen: now, Kind: "Program", Name: "Example", From: "1.0", Key: "a"},
		{Seen: now, Kind: "Program", Name: "Other", From: "1.0", Key: "c"},
	})
	if len(l) != 2 || l[0].What != "1.0 → 2.0" || l[0].Back != "" || l[1].What != "Gone. It was 1.0" {
		t.Fatalf("%+v", l)
	}
}

// Of a record holding the everyday switches and other changes, only the everyday ones are marked to be left out.
func TestRoutineChanges(t *testing.T) {
	now := time.Now()
	var list []changes.Change
	for i, c := range []changes.Change{
		{Kind: "Default speakers"}, {Kind: "Default microphone"}, {Kind: "Setting", Key: "Performance/power-plan", Name: "Power plan"},
		{Kind: "Program", Name: "Security Intelligence Update for Example"},
		{Kind: "Default printer"}, {Kind: "DNS"}, {Kind: "Program", Name: "Example"}, {Kind: "Windows"}, {Kind: "Setting", Name: "Variable refresh rate"},
	} {
		c.Seen, c.From, c.To = now, "a", "b"
		c.Key += string(rune('A' + i))
		if c.Name == "Power plan" {
			c.Key = "Performance/power-plan"
		}
		list = append(list, c)
	}
	n := 0
	for _, c := range shownChanges(list) {
		if c.Routine {
			n++
		}
	}
	if got := len(shownChanges(list)); got != 9 || n != 4 {
		t.Fatal(got, n)
	}
}

// A default printer, the addresses names are looked up with, and a program's version: each change is seen at the next
// look. What this test writes to the registry it takes away again; where it may not write, it says it was left out.
func TestPrinterDNSAndProgramUpdateAreSeen(t *testing.T) {
	wasApart, wasNoted := apart, changesAreNoted
	apart, changesAreNoted = "-three", func() bool { return true }
	defer func() {
		changes.Forget(changesPath())
		apart, changesAreNoted = wasApart, wasNoted
	}()
	// a made-up entry is made for the test and removed again; one that is already there is put back as it was
	text := func(root registry.Key, path, name string) func(string) {
		old, was := regStr(root, path, name), false
		if k, err := registry.OpenKey(root, path, registry.QUERY_VALUE); err == nil {
			_, _, err = k.GetStringValue(name)
			was = err == nil
			k.Close()
		}
		k, made, err := registry.CreateKey(root, path, registry.SET_VALUE)
		if err != nil {
			t.Skip("may not write the registry here: ", err)
		}
		k.Close()
		t.Cleanup(func() {
			if !made {
				registry.DeleteKey(root, path)
				return
			}
			if k, err := registry.OpenKey(root, path, registry.SET_VALUE); err == nil {
				defer k.Close()
				if was {
					k.SetStringValue(name, old)
				} else {
					k.DeleteValue(name)
				}
			}
		})
		return func(v string) {
			k, err := registry.OpenKey(root, path, registry.SET_VALUE)
			if err != nil {
				t.Fatal(err)
			}
			defer k.Close()
			if err := k.SetStringValue(name, v); err != nil {
				t.Fatal(err)
			}
		}
	}
	const id = "{DUSKGRASS-TEST-0000}"
	printer := text(registry.CURRENT_USER, printerKey, "Device")
	link := text(registry.LOCAL_MACHINE, netClass+id+`\Connection`, "Name")
	dns := text(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Services\Tcpip\Parameters\Interfaces\`+id, "NameServer")
	const entry = `Software\Microsoft\Windows\CurrentVersion\Uninstall\DuskgrassTestProgram`
	name, run, version := text(registry.CURRENT_USER, entry, "DisplayName"), text(registry.CURRENT_USER, entry, "UninstallString"), text(registry.CURRENT_USER, entry, "DisplayVersion")
	printer("Made-up Printer,winspool,LPT1:")
	link("Made-up network")
	dns("")
	name("Made-up Program")
	run("made-up.exe /remove")
	version("1.0")
	changes.Forget(changesPath())
	look := func() []changeShown {
		l, err := changes.Look(changesPath(), time.Now(), standing("Default printer", "DNS", "Program"))
		if err != nil {
			t.Fatal(err)
		}
		return shownChanges(l)
	}
	look()
	printer("Other Printer,winspool,LPT2:")
	dns("9.9.9.9")
	version("2.0")
	got := map[string]string{}
	for _, c := range look() {
		got[c.Name] = c.What
	}
	for name, what := range map[string]string{"Default printer": "Made-up Printer → Other Printer", "Name lookups (DNS) of Made-up network": "automatic → 9.9.9.9", "Made-up Program": "1.0 → 2.0"} {
		if got[name] != what {
			t.Errorf("%s: got %q, want %q (all: %v)", name, got[name], what, got)
		}
	}
}
