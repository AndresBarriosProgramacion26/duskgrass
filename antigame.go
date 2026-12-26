package main

import "strings"

/* While a game or its anti-cheat runs, the keyboard hook is taken out altogether: see winkey.go. */

// guarded says whether a program of this name is a game with an anti-cheat, or an anti-cheat itself.
func guarded(exe string) bool {
	n := strings.ToLower(exe)
	for _, start := range []string{"rainbowsix", "beservice", "easyanticheat", "r5apex", "valorant-win64", "fortniteclient", "faceit.", "faceitclient"} {
		if strings.HasPrefix(n, start) {
			return true
		}
	}
	return n == "cs2.exe" || n == "vgc.exe" || n == "faceitservice.exe" || n == "eac_launcher.exe" || strings.HasSuffix(n, "_be.exe") // _BE is how BattlEye's own starter is named
}
