//go:build !windows

package hosting

import "os/exec"

func quiet(*exec.Cmd) {}
