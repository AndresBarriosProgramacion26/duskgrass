package main

import "testing"

// Two parts that register the same address end Duskgrass before it opens, and only starting it shows that.
func TestNoAddressIsTakenTwice(t *testing.T) {
	handler(&hub{last: map[string][]byte{}, subs: map[*sub]bool{}, wake: make(chan struct{}, 1), quit: make(chan struct{})}, "k")
}
