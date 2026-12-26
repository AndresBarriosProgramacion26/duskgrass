package guests

import (
	"os/exec"
	"syscall"
)

// quiet keeps a command-line program from opening a black window of its own. Its app windows still show.
func quiet(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000} }
