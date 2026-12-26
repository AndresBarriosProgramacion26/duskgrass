//go:build !windows

package names

// watch is Windows' work; elsewhere the next full reading finds what is new.
func watch(string, func(string)) bool { return false }
