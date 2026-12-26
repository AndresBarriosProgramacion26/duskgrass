package protect

import (
	"errors"
	"regexp"
	"strings"
	"testing"
)

const bare = `{"mode":"Normal","PUAProtection":0,"EnableNetworkProtection":2,"ids":["56A863A9-875E-4185-98A7-B882C64B5CE5","11111111-0000-0000-0000-000000000000"],"actions":[6,1]}`

func TestTurnOnAndPutBack(t *testing.T) {
	s, err := Read(bare + "\r\n")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, i := range s.Missing() {
		ids = append(ids, i.ID)
	}
	if got := strings.Join(ids, " "); got != "unwanted network passwords hiding" {
		t.Fatal("missing:", got) // the rule that warns is left as it is
	}
	script, was := s.TurnOn(s.Missing())
	if was["unwanted"] != 0 || was["network"] != 2 || was["passwords"] != -1 {
		t.Fatal(was)
	}
	// it only ever turns on, never throws away other rules, and needs no quoting
	for _, c := range strings.Split(script, "; ") {
		if !strings.HasPrefix(c, "Set-MpPreference -") && !strings.HasPrefix(c, "Add-MpPreference -") || !strings.HasSuffix(c, " 1") {
			t.Error("unexpected:", c)
		}
		if strings.HasPrefix(c, "Set-MpPreference -AttackSurface") {
			t.Error("this would drop the other rules:", c)
		}
	}
	if !regexp.MustCompile(`^[A-Za-z0-9_ ;-]+$`).MatchString(script) {
		t.Error("the script has letters that need quoting:", script)
	}
	now := State{Mode: "Normal", PUAProtection: 1, EnableNetworkProtection: 0, IDs: []string{"9e6c4e1f-7d60-472f-ba1a-a39ef669e4b2"}, Actions: []int{1}}
	back, l := now.PutBack(was)
	if len(l) != 2 || !strings.Contains(back, "Set-MpPreference -PUAProtection 0") || !strings.Contains(back, "Remove-MpPreference") || strings.Contains(back, "NetworkProtection") {
		t.Error("put back:", back) // network was changed since, so it stays
	}
	if back, l := now.PutBack(map[string]int{"unwanted": 99}); back != "" || l != nil {
		t.Error("a damaged note was acted on:", back)
	}
}

func TestAnotherAntivirusIsLeftAlone(t *testing.T) {
	if _, err := Read(`{"mode":"Passive Mode"}`); !errors.Is(err, ErrOther) {
		t.Error(err)
	}
	if _, err := Read("Get-MpPreference : Access denied"); err == nil {
		t.Error("nonsense was read")
	}
}
