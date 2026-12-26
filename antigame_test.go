package main

import "testing"

func TestGuarded(t *testing.T) {
	for _, n := range []string{"RainbowSix.exe", "RainbowSix_Vulkan.exe", "BEService.exe", "BEService_x64.exe", "EasyAntiCheat_EOS.exe", "cs2.exe", "RainbowSix_BE.exe"} {
		if !guarded(n) {
			t.Error("not seen as a game:", n)
		}
	}
	for _, n := range []string{"explorer.exe", "Duskgrass.exe", "steam.exe", "Code.exe", "msedgewebview2.exe"} {
		if guarded(n) {
			t.Error("taken for a game:", n)
		}
	}
}
