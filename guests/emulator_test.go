package guests

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// The SDK's two programs are stood in for by scripts that note how they were called.
func fakeSDK(t *testing.T, emulator string) (Emulator, string) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell")
	}
	sdk := t.TempDir()
	log := filepath.Join(sdk, "calls")
	write := func(p, body string) {
		p = filepath.Join(sdk, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte("#!/bin/sh\necho \"$(basename $0) $*\" >> "+log+"\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write("emulator/emulator", "[ \"$1\" = -list-avds ] && { echo 'INFO | a note'; echo Pixel; echo duskgrass; exit 0; }\n"+emulator)
	write("platform-tools/adb", "case \"$*\" in *boot_completed) [ -e "+sdk+"/booted ] && echo 1;; esac\n")
	e, ok := FindEmulator(sdk, "")
	if !ok {
		t.Fatal("not found")
	}
	e.Every = 20 * time.Millisecond
	return e, log
}

func TestEmulator(t *testing.T) {
	if _, ok := FindEmulator(t.TempDir(), ""); ok {
		t.Fatal("found in an empty folder")
	}
	if _, ok := FindEmulator("", ""); ok {
		t.Fatal("found without a folder")
	}
	e, log := fakeSDK(t, "sleep 0.2; touch \"$(dirname $0)/../booted\"; sleep 2\n")
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	if err := e.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := e.Start(ctx); err != nil { // up already: not started a second time
		t.Fatal(err)
	}
	calls, _ := os.ReadFile(log)
	if n := strings.Count(string(calls), "-avd duskgrass -port 5584 -no-window"); n != 1 {
		t.Fatal(n, string(calls))
	}
}

func TestEmulatorThatStops(t *testing.T) {
	e, _ := fakeSDK(t, "exit 1\n")
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	if err := e.Start(ctx); err == nil || !strings.Contains(err.Error(), "Hypervisor Platform") {
		t.Fatal(err)
	}
}
