// Package pad turns a text file into plain text to write in, and back into the same kind of file: with its own way of
// writing letters and its own line ends, so that only what was changed is different.
package pad

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"field/peek"
)

// Most is the largest file that can be written in.
const Most = 2 << 20

var (
	utf8Mark   = []byte{0xef, 0xbb, 0xbf}
	littleMark = []byte{0xff, 0xfe}
	bigMark    = []byte{0xfe, 0xff}
)

var errNot = errors.New("This kind of file can't be changed here")

// Mark tells one content of a file from another.
func Mark(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:16]) }

// Open gives the text with every line ending in \n. A file that would not come back exactly as it was is refused.
func Open(b []byte) (string, error) {
	if len(b) > Most {
		return "", errors.New("This file is too large to change here")
	}
	s, ok := peek.Decode(b, false)
	if !ok || !bytes.Equal(encode(b, s), b) {
		return "", errNot
	}
	var out strings.Builder
	for _, l := range lines(s) {
		out.WriteString(l.text)
		if l.end != "" {
			out.WriteByte('\n')
		}
	}
	return out.String(), nil
}

// Save gives what the file has to hold for its text to be this one. was is what it holds now.
func Save(was []byte, text string) ([]byte, error) {
	s, ok := peek.Decode(was, false)
	if !ok {
		return nil, errNot
	}
	old, now := lines(s), lines(text)
	usual := usualEnd(old)
	same := func(a, b line) bool { return a.text == b.text && (a.end == "") == (b.end == "") }
	top := 0
	for top < len(old) && top < len(now) && same(old[top], now[top]) {
		now[top].end = old[top].end
		top++
	}
	for i, j := len(old)-1, len(now)-1; i >= top && j >= top && same(old[i], now[j]); i, j = i-1, j-1 {
		now[j].end = old[i].end
		now[j].kept = true
	}
	var out strings.Builder
	for i, l := range now {
		out.WriteString(l.text)
		if l.end != "" && i >= top && !l.kept {
			l.end = usual
		}
		out.WriteString(l.end)
	}
	b := encode(was, out.String())
	if len(b) > Most {
		return nil, errors.New("This is too long to save here")
	}
	return b, nil
}

type line struct {
	text, end string
	kept      bool
}

func lines(s string) (l []line) {
	for s != "" {
		i := strings.IndexAny(s, "\r\n")
		if i < 0 {
			return append(l, line{text: s})
		}
		n := 1
		if strings.HasPrefix(s[i:], "\r\n") {
			n = 2
		}
		l = append(l, line{text: s[:i], end: s[i : i+n]})
		s = s[i+n:]
	}
	return l
}

func usualEnd(l []line) string {
	n := map[string]int{}
	for _, x := range l {
		n[x.end]++
	}
	switch {
	case n["\n"] > n["\r\n"] && n["\n"] >= n["\r"]:
		return "\n"
	case n["\r"] > n["\r\n"]:
		return "\r"
	}
	return "\r\n"
}

// encode writes s the way like is written. An older Windows file that gets a letter it has no place for becomes UTF-8.
func encode(like []byte, s string) []byte {
	wide := func(little bool) []byte {
		out := bytes.Clone(like[:2])
		for _, u := range utf16.Encode([]rune(s)) {
			if little {
				out = append(out, byte(u), byte(u>>8))
			} else {
				out = append(out, byte(u>>8), byte(u))
			}
		}
		return out
	}
	switch {
	case bytes.HasPrefix(like, littleMark):
		return wide(true)
	case bytes.HasPrefix(like, bigMark):
		return wide(false)
	case bytes.HasPrefix(like, utf8Mark):
		return append(bytes.Clone(utf8Mark), s...)
	case utf8.Valid(like):
		return []byte(s)
	}
	out := make([]byte, 0, len(s))
	for _, r := range s {
		b, ok := old(r)
		if !ok {
			return []byte(s)
		}
		out = append(out, b)
	}
	return out
}

func old(r rune) (byte, bool) {
	if r < 0x80 || r >= 0xa0 && r <= 0xff {
		return byte(r), true
	}
	i, n := 0, []rune(peek.High)
	for ; i < len(n); i++ {
		if n[i] == r {
			return byte(0x80 + i), true
		}
	}
	return 0, false
}
