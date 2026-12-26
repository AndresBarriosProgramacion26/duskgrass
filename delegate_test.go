//go:build windows

package main

import (
	"runtime"
	"testing"
	"time"
	"unsafe"
)

func TestTidyAir(t *testing.T) {
	l := tidyAir([]airDevice{{"BluetoothLE#x-1", "Mouse", true}, {"Bluetooth#x-1", "Mouse", false}, {"Bluetooth#x-2", "", false}, {"BluetoothLE#x-3", "Band", false}})
	if len(l) != 2 || l[0].ID != "Bluetooth#x-1" || !l[0].On || l[1].Name != "Band" {
		t.Error(l)
	}
	if !sameAir("Bluetooth#Bluetooth00:11-aa:bb", "BluetoothLE#BluetoothLE00:11-AA:BB") || sameAir("a", "a") {
		t.Error("sameAir")
	}
}

// TestWhenTold lets Windows call Duskgrass back from a thread of its own.
func TestWhenTold(t *testing.T) {
	airReady()
	pool := factory("Windows.System.Threading.ThreadPool", "{B6BF67DD-84BD-44F8-AC1C-93EBCB9DBA91}")
	if pool == nil {
		t.Skip("Windows' threads are not here")
	}
	defer pool.release()
	for range 50 {
		came := make(chan bool, 1)
		d := whenTold("{1D1A8B8B-FA66-414F-9CBD-B65FC99D17FA}", func(from, _ *object) { came <- from != nil })
		op := pool.give(6, uintptr(unsafe.Pointer(d)))
		if op == nil {
			t.Fatal("it was not taken")
		}
		d.letGo()
		runtime.GC() // only Windows holds it now
		select {
		case ok := <-came:
			if !ok {
				t.Error("without the work itself")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("nobody called")
		}
		op.release()
	}
	time.Sleep(200 * time.Millisecond)
	delegates.Lock()
	defer delegates.Unlock()
	if len(delegates.live) != 0 {
		t.Error(len(delegates.live), "are still held")
	}
}
