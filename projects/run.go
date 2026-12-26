package projects

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
)

// Command runs the engine for real.
func Command(ctx context.Context, argv []string) ([]byte, error) {
	c := exec.CommandContext(ctx, argv[0], argv[1:]...)
	quiet(c)
	return c.Output()
}

// WSL is the program of an installed WSL. It never gives the wsl.exe in System32: on a PC without WSL that one only
// asks to install it, and Duskgrass switches no part of Windows on by itself.
func WSL(programFiles string) (string, bool) {
	if programFiles == "" {
		return "", false
	}
	p := filepath.Join(programFiles, "WSL", "wsl.exe")
	i, err := os.Stat(p)
	return p, err == nil && !i.IsDir()
}
