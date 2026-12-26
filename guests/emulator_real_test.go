package guests

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// With DUSKGRASS_REAL_ANDROID naming an Android SDK that has an emulator made, and scrcpy to hand, Android is really
// started, its apps listed, one opened in a window, and Android shut down again.
func TestRealAndroid(t *testing.T) {
	sdk := os.Getenv("DUSKGRASS_REAL_ANDROID")
	if sdk == "" {
		t.Skip("DUSKGRASS_REAL_ANDROID is not set")
	}
	e, ok := FindEmulator(sdk, "")
	scrcpy, err := exec.LookPath("scrcpy")
	if !ok || err != nil {
		t.Fatal("the emulator or scrcpy is not there")
	}
	ctx, stop := context.WithTimeout(context.Background(), 15*time.Minute)
	defer stop()
	e.More = strings.Fields(os.Getenv("DUSKGRASS_ANDROID_ARGS")) // such as -accel off, on a machine without virtualization
	began := time.Now()
	if err := e.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Log("Android up after", time.Since(began).Round(time.Second))
	defer func() {
		if err := e.Stop(context.Background()); err != nil {
			t.Error(err)
		}
	}()
	p := Phone{Scrcpy: scrcpy, Serial: e.Serial(), Adb: e.Adb}
	l, err := p.Apps(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(len(l), "apps", l)
	a, err := Find(l, "Settings")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Open(ctx, a); err != nil {
		t.Fatal(err)
	}
	if after := os.Getenv("DUSKGRASS_AFTER_OPEN"); after != "" { // a look at the screen
		time.Sleep(time.Minute)
		if out, err := exec.Command("sh", "-c", after).CombinedOutput(); err != nil {
			t.Log(string(out), err)
		}
	}
}
