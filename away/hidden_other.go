//go:build !windows

package away

import "io/fs"

func hidden(fs.FileInfo) bool { return false }
