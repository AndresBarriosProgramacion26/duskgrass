package within

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"field/names"
)

func open(f names.File) (Opened, int64, error) {
	r, err := os.Open(filepath.Join(f.Dir, f.Name))
	if err != nil {
		return nil, 0, err
	}
	i, err := r.Stat()
	return r, i.Size(), err
}

func TestKinds(t *testing.T) {
	for name, want := range map[string]string{
		"lo.pdf": "marigold invoice|café naïve|supplier LETTER", "rl.pdf": "total due 48,250.00|zebra", "a.docx": "Supplier letter|Marigold Invoice|4500",
		"w.xlsx": "marigold & co|48,250|Rice", "w.ods": "marigold & co|48,250|12.5",
	} {
		f, size, err := open(names.File{Dir: "testdata", Name: name})
		if err != nil {
			t.Fatal(err)
		}
		s, err := Text(name, f, size)
		f.Close()
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
		for _, q := range strings.Split(want, "|") {
			if line, ok := Match(s, Words(`"`+q+`"`), name[len(name)-3:] == "pdf"); !ok || line == "" {
				t.Errorf("%s: %q is not found in %.200q", name, q, s)
			}
		}
		if _, ok := Match(s, Words("marigold quartz"), true); ok {
			t.Errorf("%s: a word that is not in it was found", name)
		}
	}
}

// A file cut short or with any byte changed is an error or a wrong text, never a crash and never without end.
func TestDamaged(t *testing.T) {
	l, _ := filepath.Glob("testdata/*")
	for _, p := range l {
		whole, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		for i := range 400 {
			b := bytes.Clone(whole)
			if i%4 == 0 {
				b = b[:len(b)*i/400]
			} else {
				for k := range i % 7 * 3 {
					b[(i*7919+k*104729)%len(b)] ^= byte(i + k + 1)
				}
			}
			from := time.Now()
			Text(p, bytes.NewReader(b), int64(len(b)))
			if d := time.Since(from); d > longest+5*time.Second {
				t.Fatalf("%s, change %d: %v", p, i, d)
			}
		}
	}
}

func TestMatch(t *testing.T) {
	for _, c := range []struct {
		s, q  string
		loose bool
		want  string
		ok    bool
	}{
		{"One two\r\n three", `"two three"`, false, "One two three", true},
		{"One two three", "three one", false, "One two three", true},
		{"One two three", "one four", false, "", false},
		{"In vo ice of the shop", "invoice", true, "In vo ice of the shop", true},
		{"In vo ice", "invoice", false, "", false},
		{"the ﬁnal ﬂoor", "final floor", false, "the ﬁnal ﬂoor", true},
		{"Ünal ලංකා", "ünal ලංකා", false, "Ünal ලංකා", true},
		{"it’s", "it's", false, "it’s", true},
		{"", "x", false, "", false},
	} {
		if got, ok := Match(c.s, Words(c.q), c.loose); got != c.want || ok != c.ok {
			t.Errorf("%q in %q: %q %v", c.q, c.s, got, ok)
		}
	}
	line, _ := Match(strings.Repeat("ලංකා word ", 100)+"needle "+strings.Repeat("ලංකා word ", 100), Words("needle"), false)
	if !strings.Contains(line, "needle") || strings.ContainsRune(line, '\uFFFD') || len(line) > 260 {
		t.Errorf("%q", line)
	}
	for _, n := range []string{"a.txt", "B.PDF", "c.docx"} {
		if !Can(n) {
			t.Error(n)
		}
	}
	for _, n := range []string{"a.exe", "~$c.docx", "png", "d.jpg"} {
		if Can(n) {
			t.Error(n)
		}
	}
}

func TestSearch(t *testing.T) {
	d := t.TempDir()
	var own, far []names.File
	for i := range 300 {
		n := names.File{Dir: d, Name: "n" + strings.Repeat("x", i) + ".txt"}
		text := "nothing"
		if i%3 == 0 {
			text = "the needle is here"
		}
		if i < 200 {
			if err := os.WriteFile(filepath.Join(d, n.Name), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if i%2 == 0 {
			own = append(own, n)
		} else {
			far = append(far, n)
		}
	}
	var tries atomic.Int32
	from := Source{Own: func() ([]names.File, bool) { return own, true }, Drives: func() ([]names.File, bool) { return far, tries.Add(1) > 2 }, Open: open}
	s := &Search{}
	var st State
	for i := 0; i < 100 && !st.Done; i++ {
		st = s.Ask("needle", from)
		time.Sleep(50 * time.Millisecond)
	}
	if !st.Done || len(st.Files) != 67 || st.Read != 300 || st.Of != 300 || st.Files[0].Line != "the needle is here" {
		t.Errorf("done %v, %d files, %d of %d", st.Done, len(st.Files), st.Read, st.Of)
	}
	n := tries.Load()
	if s.Ask("needle", from); tries.Load() != n {
		t.Error("a finished search was done again")
	}
	if st = s.Ask("  ", from); !st.Done || st.Files == nil {
		t.Error("no words")
	}

	// a new question ends the one before
	hold := make(chan struct{})
	var opened atomic.Int32
	slow := from
	slow.Open = func(names.File) (Opened, int64, error) { opened.Add(1); <-hold; return nil, 0, errors.New("gone") }
	s.Ask("slow", slow)
	time.Sleep(50 * time.Millisecond)
	s.Ask("needle", from)
	close(hold)
	time.Sleep(50 * time.Millisecond)
	if n := opened.Load(); n > 2*readers+1 {
		t.Errorf("the old search went on for %d files", n)
	}
	s.End()
}

func TestOtherWays(t *testing.T) {
	for _, c := range []struct{ q, in string }{{"invoices", "One invoice."}, {"policies", "the returns policy"}, {"creme brulee", "Crème brûlée for six"}, {"crème", "creme caramel"}} {
		if _, ok := Match(c.in, Words(c.q), false); !ok {
			t.Errorf("%q not found in %q", c.q, c.in)
		}
	}
}
