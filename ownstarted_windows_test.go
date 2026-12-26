package main

import (
	"encoding/base64"
	"testing"
)

func TestTheWatchLetsItsOwnScriptPass(t *testing.T) {
	enc := func(s string) string {
		b := []byte{}
		for _, c := range []byte(s) {
			b = append(b, c, 0)
		}
		return "-NoProfile -WindowStyle Hidden -EncodedCommand " + base64.StdEncoding.EncodeToString(b)
	}
	ours, other := enc("Set-DnsClientServerAddress -InterfaceIndex 1 -ResetServerAddresses"), enc("Get-Process")
	line := func(args string) string { return `"C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe" ` + args }
	if warnsOf(line(ours)) == "" {
		t.Fatal("the made-up line is not one the watch warns of, so this proves nothing")
	}
	ownStarted.Store(ours, true)
	defer ownStarted.Delete(ours)
	if why := warnsOf(line(ours)); why != "" {
		t.Error("Duskgrass warns about itself: ", why)
	}
	if warnsOf(line(other)) == "" || warnsOf(line(ours)+" -NoExit") == "" {
		t.Error("another script passed as Duskgrass's own")
	}
}
