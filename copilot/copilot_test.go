package copilot

import (
	"testing"
	"time"
)

var start = time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

func TestOnlyWhatLasts(t *testing.T) {
	w := &Watch{}
	stuck := Seen{Stuck: []string{"Editor"}, Memory: 95}
	if ring, _ := w.Look(start, stuck, false); ring || len(w.Offers()) != 0 {
		t.Fatal("too soon", w.Offers())
	}
	ring, changed := w.Look(start.Add(stuckFor), stuck, false)
	if !ring || !changed || len(w.Offers()) != 1 || w.Offers()[0].Area != "running" {
		t.Fatal(ring, changed, w.Offers())
	}
	if ring, changed := w.Look(start.Add(fullFor), stuck, false); ring || !changed || len(w.Offers()) != 2 {
		t.Fatal("memory makes no sound, and the same stuck program not twice", ring, w.Offers())
	}
	if _, changed := w.Look(start.Add(11*time.Minute), Seen{}, false); !changed || len(w.Offers()) != 0 {
		t.Fatal("it stayed", w.Offers())
	}
}

func TestQuietAndThreeADay(t *testing.T) {
	w := &Watch{}
	disk := Seen{Disks: []Disk{{"C:", 10 << 30, 900 << 30}, {"D:", 500 << 30, 900 << 30}}}
	if ring, _ := w.Look(start, disk, true); ring || len(w.Offers()) != 1 || w.Offers()[0].Note != "10 GB of 900 GB left" {
		t.Fatal("hushed", ring, w.Offers())
	}
	if ring, _ := w.Look(start.Add(time.Minute), disk, false); !ring {
		t.Fatal("still wrong after the quiet")
	}
	rings := 1
	for i := range 6 {
		at := start.Add(time.Duration(i+2) * time.Minute)
		w.Look(at, Seen{}, false)
		if ring, _ := w.Look(at, disk, false); ring {
			rings++
		}
	}
	if rings != sounds {
		t.Fatal(rings)
	}
	w.Look(start.Add(23*time.Hour), Seen{}, false)
	if ring, _ := w.Look(start.Add(24*time.Hour), disk, false); !ring {
		t.Fatal("a new day")
	}
}
