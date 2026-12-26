//go:build windows && !faults

package main

// Breaking on purpose is only in builds made for test/fallback.ps1.
func faultAt(string)              {}
func faultSaid(string)            {}
func faultURL(u string) string    { return u }
func faultBarURL(u string) string { return u }
