package pad

import (
	"bytes"
	"testing"
)

func TestSave(t *testing.T) {
	for name, c := range map[string][3]string{ // the file, the text that is saved, the file then
		"windows":       {"a\r\nb\r\n", "a\nB\n", "a\r\nB\r\n"},
		"unix":          {"a\nb", "a\nb\nc", "a\nb\nc"},
		"mixed":         {"a\r\nb\nc\r\nd\n", "a\nb\nnew\nc\nd\n", "a\r\nb\nnew\r\nc\r\nd\n"},
		"mark":          {"\xef\xbb\xbfa", "ü", "\xef\xbb\xbfü"},
		"little":        {"\xff\xfea\x00\r\x00\n\x00", "a\nද\n", "\xff\xfea\x00\r\x00\n\x00\xaf\x0d\r\x00\n\x00"},
		"big":           {"\xfe\xff\x00a", "b", "\xfe\xff\x00b"},
		"older":         {"a long line, caf\xe9 \x80", "a long line, café €!", "a long line, caf\xe9 \x80!"},
		"older, new":    {"a long line, caf\xe9", "a long line, café ද", "a long line, café ද"},
		"empty":         {"", "a\nb", "a\r\nb"},
		"to nothing":    {"a\r\n", "", ""},
		"last line end": {"a\r\nb", "a\nb\n", "a\r\nb\r\n"},
		"end taken off": {"a\nb\n", "a\nb", "a\nb"},
	} {
		if _, err := Open([]byte(c[0])); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if b, err := Save([]byte(c[0]), c[1]); err != nil || string(b) != c[2] {
			t.Errorf("%s: %q %v", name, b, err)
		}
	}
}

func TestSame(t *testing.T) {
	for _, s := range []string{"", "a", "\r\n\r\n", "a\rb\r", "a\n\rb", "ලංකා\t\f\n", "\xff\xfe\x3d\xd8\x00\xde", "caf\xe9 and more of it"} {
		text, err := Open([]byte(s))
		if err != nil {
			t.Errorf("%q: %v", s, err)
			continue
		}
		if b, err := Save([]byte(s), text); err != nil || !bytes.Equal(b, []byte(s)) {
			t.Errorf("%q became %q", s, b)
		}
	}
	for _, s := range []string{"a\x00b", "\xff\xfea", "\xff\xfe\x00\xd8", "MZ\x90\x00\x03"} { // half a letter, or no text
		if _, err := Open([]byte(s)); err == nil {
			t.Errorf("%q was opened", s)
		}
	}
	if _, err := Open(make([]byte, Most+1)); err == nil {
		t.Error("too large")
	}
}
