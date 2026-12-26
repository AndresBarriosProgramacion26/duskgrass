package names

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSearch(t *testing.T) {
	d := t.TempDir()
	for _, p := range []string{"docs/Price list 2031.xlsx", "docs/old price.txt", "docs/apricePart.txt", "docs/node_modules/price.js", ".hidden/price.txt", "docs/Prices"} {
		p = filepath.Join(d, p)
		os.MkdirAll(filepath.Dir(p), 0o700)
		if filepath.Ext(p) == "" {
			os.Mkdir(p, 0o700)
		} else {
			os.WriteFile(p, nil, 0o600)
		}
	}
	var f Finder
	l, whole := f.Search([]string{filepath.Join(d, "docs"), d}, "price", 10)
	if !whole || len(l) != 4 || l[3].Name != "apricePart.txt" || l[2].Name != "old price.txt" {
		t.Fatal(whole, l)
	}
	if l, _ = f.Search(nil, "LIST price", 10); len(l) != 1 || l[0].Dir != filepath.Join(d, "docs") {
		t.Fatal(l)
	}
	if l, _ = f.Search(nil, "  ", 10); len(l) != 0 {
		t.Fatal("an empty search found something")
	}
}

func write(t *testing.T, root string, paths ...string) {
	for _, p := range paths {
		p = filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestEverywhere(t *testing.T) {
	c, e := t.TempDir(), t.TempDir()
	write(t, c, "docs/price.txt", "Windows/price.dll", "old/Windows/price 2.txt", "Program Files/x/price.exe", "$Recycle.Bin/price", "tools/node_modules/price.js")
	write(t, e, "work/Größe price.txt", "SteamLibrary/steamapps/common/price.pak", "İprice.txt")
	docs := filepath.Join(c, "docs")
	var f Finder
	var l []File
	whole := false
	for end := time.Now().Add(5 * time.Second); !whole && time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		l, whole = f.Everywhere([]string{docs}, []string{c, e}, "price", 50)
	}
	got := []string{}
	for _, x := range l {
		got = append(got, filepath.Join(x.Dir, x.Name))
	}
	slices.Sort(got)
	want := []string{filepath.Join(docs, "price.txt"), filepath.Join(c, "old/Windows/price 2.txt"), filepath.Join(e, "work/Größe price.txt"), filepath.Join(e, "İprice.txt")}
	slices.Sort(want)
	if !whole || !slices.Equal(got, want) {
		t.Fatalf("whole %v\ngot  %q\nwant %q", whole, got, want)
	}
	if l, _ = f.Everywhere([]string{docs}, []string{c, e}, "GRÖSSE", 5); len(l) != 0 {
		t.Fatal(l)
	}
	if l, _ = f.Everywhere([]string{docs}, []string{c, e}, "größe PRICE", 5); len(l) != 1 || l[0].Dir != filepath.Join(e, "work") {
		t.Fatal(l)
	}
	if l, _ = f.Search([]string{docs}, "price", 50); len(l) != 1 {
		t.Fatal("the box looks in more than the person's own folders", l)
	}
}

// Many names: the best are the same whether or not the search threw the rest away on its way.
func TestMany(t *testing.T) {
	l := &list{}
	root := l.add("/x", -1, 0, true)
	for i := range 60000 {
		l.add(fmt.Sprintf("part %05d", i), root, int64(i), false)
	}
	got := match([]*list{l}, "a", 200)
	if len(got) != 200 || got[0].Name != "part 59999" || got[199].Name != "part 59800" {
		t.Fatal(len(got), got[0], got[len(got)-1])
	}
}

// A search while the drive is still being read; run with -race.
func TestGrowing(t *testing.T) {
	d := t.TempDir()
	for i := range 45 {
		for j := range 1000 {
			if j == 0 {
				os.MkdirAll(filepath.Join(d, fmt.Sprint(i)), 0o700)
			}
			if f, err := os.Create(filepath.Join(d, fmt.Sprint(i), fmt.Sprintf("name%d", j))); err == nil {
				f.Close()
			}
		}
	}
	var f Finder
	n := 0
	for whole := false; !whole; {
		var l []File
		l, whole = f.Everywhere(nil, []string{d}, "name", 100000)
		if len(l) < n {
			t.Fatal("names were lost", n, len(l))
		}
		n = len(l)
	}
	if n != 45000 {
		t.Fatal(n)
	}
}

func BenchmarkMillion(b *testing.B) {
	l := &list{}
	root := l.add("/x", -1, 0, true)
	for i := range 1000000 {
		l.add(fmt.Sprintf("some document number %07d.txt", i), root, int64(i), false)
	}
	b.ReportMetric(float64(cap(l.text)+cap(l.low)+cap(l.all)*16)/1e6, "MB")
	for b.Loop() {
		match([]*list{l}, "number 99", 200)
	}
}

func TestLists(t *testing.T) {
	d := t.TempDir()
	mine := filepath.Join(d, "mine")
	os.MkdirAll(filepath.Join(mine, "deep"), 0o700)
	for i, n := range []string{"mine/old.txt", "mine/deep/new.txt", "mine/no.exe", "far.txt"} {
		p := filepath.Join(d, filepath.FromSlash(n))
		os.WriteFile(p, nil, 0o600)
		at := time.Unix(int64(1000+i), 0)
		os.Chtimes(p, at, at)
	}
	f, want := &Finder{}, func(n string) bool { return strings.HasSuffix(n, ".txt") }
	own, whole := f.Own([]string{mine}, want)
	if !whole || len(own) != 2 || own[0].Name != "new.txt" || own[1].Name != "old.txt" {
		t.Error(own, whole)
	}
	var far []File
	for i := 0; i < 100; i++ {
		if far, whole = f.Drives([]string{mine}, []string{d}, want); whole {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !whole || len(far) != 1 || far[0].Name != "far.txt" || far[0].Dir != d {
		t.Error(far, whole)
	}
}

// A file that appeared after the last reading is found at once, once, and what a reading leaves out stays out.
func TestNewSinceTheReading(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "old quote.txt"), nil, 0o600)
	var f Finder
	if l, _ := f.Search([]string{root}, "quote", 10); len(l) != 1 {
		t.Fatal(l)
	}
	for _, p := range []string{"new quote.txt", filepath.Join("node_modules", "quote.js"), "old quote.txt"} {
		os.MkdirAll(filepath.Dir(filepath.Join(root, p)), 0o700)
		os.WriteFile(filepath.Join(root, p), nil, 0o600)
		f.saw(root, filepath.Join(root, p))
	}
	l, _ := f.Search([]string{root}, "quote", 10)
	got := []string{}
	for _, x := range l {
		got = append(got, x.Name)
	}
	slices.Sort(got)
	if !slices.Equal(got, []string{"new quote.txt", "old quote.txt"}) {
		t.Fatal(got)
	}
	os.Remove(filepath.Join(root, "new quote.txt"))
	if l, _ := f.Search([]string{root}, "new quote", 10); len(l) > 0 && l[0].Name == "new quote.txt" {
		t.Error("a file that is gone was still found")
	}
}
