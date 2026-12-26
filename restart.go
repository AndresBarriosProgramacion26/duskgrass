//go:build windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
)

// startAgain ends this Duskgrass and starts the next, which puts the restored files in before it reads any.
func (h *hub) startAgain() error {
	if h.measure { // a test starts the next one itself
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	args := slices.DeleteFunc(slices.Clone(os.Args[1:]), func(a string) bool {
		return a == "--setup" || a == "--signin" || a == "--again" || strings.HasPrefix(a, "--open=")
	})
	if err := exec.Command(exe, append(args, "--again", "--show")...).Start(); err != nil {
		return errors.New("Close Duskgrass and open it again to finish")
	}
	h.once.Do(func() { close(h.quit) })
	return nil
}
