package inuse

import (
	"slices"
	"testing"
)

func TestNow(t *testing.T) {
	got := Now([]Use{
		{Key: `C:#Program Files#Example#meet.exe`, Start: 20},
		{Key: "Microsoft.WindowsCamera_8wekyb3d8bbwe", Start: 30},
		{Key: `C:#Old#done.exe`, Start: 20, Stop: 25},
		{Key: `C:#Old#crashed.exe`, Start: 5},
		{Key: `C:#Old#never.exe`},
	}, 10)
	if !slices.Equal(got, []string{"Meet", "WindowsCamera"}) {
		t.Fatal(got)
	}
}
