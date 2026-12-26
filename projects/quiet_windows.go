package projects

import (
	"os/exec"
	"syscall"
)

// quiet keeps the engine from opening a black window.
func quiet(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000} }
