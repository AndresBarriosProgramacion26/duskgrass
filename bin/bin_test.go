package bin

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unicode/utf16"
)

func note(version uint64, p string, at time.Time) []byte {
	b := binary.LittleEndian.AppendUint64(nil, version)
	b = binary.LittleEndian.AppendUint64(b, 5)
	b = binary.LittleEndian.AppendUint64(b, uint64((at.UnixMilli()+11644473600000)*10000))
	u := utf16.Encode([]rune(p + "\x00"))
	if version == 2 {
		b = binary.LittleEndian.AppendUint32(b, uint32(len(u)))
	}
	for _, c := range u {
		b = binary.LittleEndian.AppendUint16(b, c)
	}
	if version == 1 {
		b = append(b, make([]byte, 544-len(b))...)
	}
	return b
}

func TestList(t *testing.T) {
	d, now := t.TempDir(), time.Now()
	put := func(n string, b []byte) { os.WriteFile(filepath.Join(d, n), b, 0o644) }
	put("$IAAA.txt", note(2, `C:\Users\x\ü ග.txt`, now.Add(-time.Hour)))
	put("$RAAA.txt", []byte("hello"))
	put("$IBBB", note(1, `C:\Old folder`, now))
	os.Mkdir(filepath.Join(d, "$RBBB"), 0o755)
	put("$ICCC", note(2, `C:\gone`, now))    // its thing is missing
	put("$IDDD", []byte("short"))            // damaged
	put("$IEEE", note(9, `C:\x\new`, now))   // a kind nobody knows
	put("$IFFF", note(2, `\\pc\share`, now)) // not on a drive
	put("desktop.ini", nil)
	for _, n := range []string{"DDD", "EEE", "FFF"} {
		put("$R"+n, nil)
	}
	l := List([]string{d, filepath.Join(d, "not there")})
	if len(l) != 2 || l[0].Name != "Old folder" || l[0].From != "C:" || !l[0].Folder || l[1].Name != "ü ග.txt" || l[1].From != `C:\Users\x` || l[1].Size != 5 || l[0].Time/1000 != now.Unix() {
		t.Fatalf("%+v", l)
	}
	if _, err := Pick(l, []string{l[0].ID, "x"}); err != ErrGone {
		t.Error(err)
	}
	if s := Since(l, []string{`c:\users\X\ü ග.txt`}, now.Add(-time.Minute)); len(s) != 0 {
		t.Error("an older one with the same path")
	}
	if s := Since(l, []string{`c:\users\X\ü ග.txt`}, now.Add(-2*time.Hour)); len(s) != 1 {
		t.Error("not found")
	}
	if left := Destroy(l[1:]); left != 0 {
		t.Error(left)
	}
	if l = List([]string{d}); len(l) != 1 || l[0].Name != "Old folder" {
		t.Errorf("it took the wrong one: %+v", l)
	}
}

func FuzzParse(f *testing.F) {
	f.Add(note(2, `C:\a`, time.Now()))
	f.Fuzz(func(t *testing.T, b []byte) { parse(b) })
}
