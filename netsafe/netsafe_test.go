package netsafe

import (
	"strings"
	"testing"
)

const card = "{11111111-2222-3333-4444-555555555555}"

func TestTurnOnAndPutBack(t *testing.T) {
	s, err := Read(`{"encryption":true,"upgraded":[],"llmnr":"","cards":[{"id":"` + card + `","dns":"","netbios":"0"},{"id":"x'; calc","dns":"","netbios":"0"}]}`)
	if err != nil || len(s.Cards) != 1 || len(s.Missing()) != 3 {
		t.Fatal(err, s)
	}
	script, was := s.TurnOn(s.Missing())
	for _, want := range []string{"AllowFallbackToUdp $true", "-ServerAddresses 1.1.1.1,", "EnableMulticast 0", "Tcpip_" + card} {
		if !strings.Contains(script, want) {
			t.Error("missing", want)
		}
	}
	if strings.Contains(script, "calc") {
		t.Fatal("an odd name reached the script")
	}
	now := State{Encryption: true, Upgraded: servers, LLMNR: "0", Cards: []Card{{card, strings.Join(servers[:2], ","), "2"}}}
	if len(now.Missing()) != 0 {
		t.Fatal(now.Missing())
	}
	back, l := now.PutBack(was)
	if len(l) != 3 || !strings.Contains(back, "-ResetServerAddresses") || !strings.Contains(back, "Remove-ItemProperty") || !strings.Contains(back, "NetbiosOptions 0") {
		t.Fatal(l, back)
	}
	// somebody picked other servers since, so those stay
	now.Cards[0].DNS = "9.9.9.9"
	if back, _ := now.PutBack(was); strings.Contains(back, "DnsClient") {
		t.Fatal("undid what was changed since", back)
	}
}

func TestOwnServersComeBackAndOldWindowsIsLeft(t *testing.T) {
	s := State{Encryption: true, LLMNR: "0", Cards: []Card{{card, "9.9.9.9,149.112.112.112", "2"}}}
	_, was := s.TurnOn(s.Missing())
	s.Cards[0].DNS = "1.1.1.1"
	if back, _ := s.PutBack(was); !strings.Contains(back, "-ServerAddresses 9.9.9.9,149.112.112.112") {
		t.Fatal(back)
	}
	s = State{Cards: []Card{{card, "", "2"}}, LLMNR: "0"}
	if len(s.Missing()) != 0 {
		t.Fatal("offered encryption to a Windows without it")
	}
}
