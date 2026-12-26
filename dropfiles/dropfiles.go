// Package dropfiles reads and writes the list of files as Windows' clipboard carries it (CF_HDROP).
package dropfiles

import (
	"encoding/binary"
	"slices"
	"strings"
	"unicode/utf16"
)

const head = 20 // the DROPFILES header: where the list starts, a point, and whether the names are wide

// Pack makes the bytes of a CF_HDROP for these paths.
func Pack(paths []string) []byte {
	l := append(utf16.Encode([]rune(strings.Join(paths, "\x00"))), 0, 0)
	b := make([]byte, head+2*len(l))
	binary.LittleEndian.PutUint32(b, head)
	binary.LittleEndian.PutUint32(b[16:], 1)
	for i, u := range l {
		binary.LittleEndian.PutUint16(b[head+2*i:], u)
	}
	return b
}

// Paths reads what Pack makes, and what File Explorer does. Anything else gives nothing.
func Paths(b []byte) []string {
	if len(b) < head || binary.LittleEndian.Uint32(b[16:]) == 0 {
		return nil
	}
	at := int(binary.LittleEndian.Uint32(b))
	if at < head || at > len(b) {
		return nil
	}
	var l []string
	var one []uint16
	for i := at; i+1 < len(b); i += 2 {
		if u := binary.LittleEndian.Uint16(b[i:]); u != 0 {
			one = append(one, u)
			continue
		}
		if len(one) == 0 {
			return l
		}
		l = append(l, string(utf16.Decode(one)))
		one = slices.Clip(one[:0])
	}
	return nil // cut off
}
