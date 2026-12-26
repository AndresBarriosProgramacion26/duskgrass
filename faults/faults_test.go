package faults

import (
	"testing"
	"time"
)

func TestList(t *testing.T) {
	var k Kept
	at := time.UnixMilli(1000)
	found := []Fault{{ID: "net"}, {ID: "antivirus", Security: true}}
	l, changed := k.List(found, at)
	if !changed || len(l) != 2 || l[0].ID != "antivirus" || l[1].Since != 1000 {
		t.Fatal(l, changed)
	}
	k.Set("net", true)
	k.Set("antivirus", true)
	l, _ = k.List(append(found, Fault{ID: "drive"}), at.Add(time.Second))
	if l[0].Later || l[1].ID != "drive" || !l[2].Later || l[2].Since != 1000 {
		t.Fatal(l)
	}
	if _, changed = k.List(append(found, Fault{ID: "drive"}), at.Add(2*time.Second)); changed {
		t.Fatal("nothing changed")
	}
	k.List(nil, at)
	l, _ = k.List(found[:1], at.Add(time.Minute))
	if l[0].Later || l[0].Since == 1000 {
		t.Fatal("a fault that came back is news", l)
	}
}
