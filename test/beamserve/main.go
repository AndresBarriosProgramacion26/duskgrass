// Offers one file the way Send to phone does, on this machine, and prints the address. For test/phone.js.
package main

import (
	"fmt"
	"net"
	"os"
	"time"

	"field/beam"
)

func main() {
	ip := net.IPv4(127, 0, 0, 1)
	if home, err := beam.Home(); err == nil {
		ip = home // a browser treats this as a phone does: not a secure address
	}
	s, err := beam.Start(os.Args[1], ip, 2*time.Minute)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(s.URL)
	os.Stdin.Read(make([]byte, 1)) // until the test is done with it
}
