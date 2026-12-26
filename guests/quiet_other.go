//go:build !windows

package guests

import "os/exec"

func quiet(*exec.Cmd) {}
