package shop

import (
	"strings"
	"testing"
)

func TestWindows(t *testing.T) {
	u, err := Windows("\ufeff" + `{"last":"2026-12-09","waiting":[
		{"title":"Preview","type":1,"kinds":["cd5ffd1e-e932-4e3a-bf74-18bf0b1bbd83"],"extra":true,"size":5,"reboot":true},
		{"title":"Phone driver","type":2,"kinds":[],"extra":false,"size":7,"reboot":false},
		{"title":"Definitions","type":1,"kinds":["E0789628-CE08-4437-BE74-2495B842F43B"],"extra":false,"size":9,"reboot":false}]}`)
	if err != nil || u.Last != "2026-12-09" || len(u.Waiting) != 3 {
		t.Fatal(u, err)
	}
	if u.Waiting[0].Kind != "security" || u.Waiting[1].Kind != "driver" || u.Waiting[2].Kind != "other" || !u.Waiting[2].Extra {
		t.Fatal(u.Waiting)
	}
	if u, err := Windows(`{"last":"","waiting":[]}`); err != nil || u.Waiting == nil {
		t.Fatal("nothing waiting is an empty list", u, err)
	}
	for _, bad := range []string{"", "Exception from HRESULT: 0x80072EE2", "{cut"} {
		if _, err := Windows(bad); err == nil {
			t.Fatal("read as an answer: " + bad)
		}
	}
}

func TestWaysBack(t *testing.T) {
	u, err := Windows(`{"waiting":[
		{"title":"BIOS","type":2,"class":"Firmware","id":"11111111-1111-1111-1111-111111111111"},
		{"title":"Definitions","type":1,"kinds":["e0789628-ce08-4437-be74-2495b842f43b"],"undo":true},
		{"title":"Fix","type":1,"kinds":[],"undo":true},
		{"title":"Stays","type":1,"kinds":[]}]}`)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]Waiting{}
	for _, w := range u.Waiting {
		by[w.Name] = w
	}
	if by["BIOS"].Kind != "firmware" || by["BIOS"].ID != "" || !by["Definitions"].Grave || by["Fix"].Grave || !by["Stays"].Grave {
		t.Fatal(u.Waiting)
	}
}

func TestInstall(t *testing.T) {
	const id = "0fa1201d-4330-4fa8-8ae9-b877473b6441"
	for _, bad := range []string{"", "x", id + "'; Remove-Item C:\\x; '", "{" + id + "}", id + "\n"} {
		if _, err := Install(bad, true); err == nil {
			t.Fatal("went into a script that runs as administrator: " + bad)
		}
	}
	with, _ := Install(id, true)
	without, _ := Install(id, false)
	if !strings.Contains(with, "Checkpoint-Computer") || strings.Contains(without, "Checkpoint-Computer") || !strings.Contains(with, "'"+id+"'") || strings.Index(with, "Checkpoint") > strings.Index(with, ".Download()") {
		t.Fatal(with)
	}
	for code, good := range map[uint32]bool{0: true, 10: true, 4: false, 5: false, 6: false, 7: false, 1: false} {
		if _, err := Installation("X", code); (err == nil) != good {
			t.Fatal(code, err)
		}
	}
}
