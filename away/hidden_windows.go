package away

import (
	"io/fs"
	"syscall"
)

// hidden is also true for files that are only in the cloud, because moving one would download it first.
func hidden(i fs.FileInfo) bool {
	const hide, system, offline, recall = 2, 4, 0x1000, 0x400000
	a, ok := i.Sys().(*syscall.Win32FileAttributeData)
	return ok && a.FileAttributes&(hide|system|offline|recall) != 0
}
