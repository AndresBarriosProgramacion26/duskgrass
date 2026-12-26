package arch

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"github.com/klauspost/compress/zstd"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var ctx = context.Background()

func made(t *testing.T, name string, b []byte) string {
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func zipOf(names ...string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, n := range names {
		w, _ := z.Create(n)
		w.Write([]byte(n))
	}
	z.Close()
	return b.Bytes()
}

func tree(dir string) string {
	var l []string
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, _ error) error {
		if !d.IsDir() {
			r, _ := filepath.Rel(dir, p)
			l = append(l, filepath.ToSlash(r))
		}
		return nil
	})
	return strings.Join(l, " ")
}

func TestNamesStayInside(t *testing.T) {
	for _, bad := range []string{"../x", "a/../../x", `..\x`, "/etc/x", `C:\x`, `\\server\x`, "a/.."} {
		to := t.TempDir()
		if _, err := (Job{From: made(t, "a.zip", zipOf("ok.txt", bad)), Room: 1e6}).Extract(ctx, to); err != ErrOutside {
			t.Error(bad, err)
		}
		if _, err := os.Stat(filepath.Join(to, "..", "x")); err == nil {
			t.Error("it got out:", bad)
		}
	}
	to := t.TempDir()
	r, err := (Job{From: made(t, "a.zip", zipOf("a:b.txt", "nul.txt", "COM1", "end. ", "./deep//er/x", "com10", `win\dows.txt`)), Room: 1e6}).Extract(ctx, to)
	if got := tree(to); err != nil || r.Files != 7 || got != "_COM1 _nul.txt a_b.txt com10 deep/er/x end_ win/dows.txt" {
		t.Error(got, err, r)
	}
}

func TestSameNameTwice(t *testing.T) {
	to := t.TempDir()
	(Job{From: made(t, "a.zip", zipOf("a?.txt", "a*.txt")), Room: 1e6}).Extract(ctx, to)
	if got := tree(to); got != "a_ (2).txt a_.txt" {
		t.Error(got)
	}
}

func TestLinksAreLeftOut(t *testing.T) {
	var b bytes.Buffer
	g := gzip.NewWriter(&b)
	w := tar.NewWriter(g)
	w.WriteHeader(&tar.Header{Name: "out", Typeflag: tar.TypeSymlink, Linkname: "/etc"})
	w.WriteHeader(&tar.Header{Name: "hard", Typeflag: tar.TypeLink, Linkname: "../../x"})
	w.WriteHeader(&tar.Header{Name: "out/file", Typeflag: tar.TypeReg, Size: 2, Mode: 0o644, ModTime: time.Unix(1.7e9, 0)})
	w.Write([]byte("hi"))
	w.Close()
	g.Close()
	to := t.TempDir()
	r, err := (Job{From: made(t, "a.tar.gz", b.Bytes()), Room: 1e6}).Extract(ctx, to)
	if err != nil || r.Links != 2 || r.Files != 1 || tree(to) != "out/file" {
		t.Error(r, err, tree(to))
	}
	if i, _ := os.Stat(filepath.Join(to, "out/file")); i.ModTime().Unix() != 1.7e9 {
		t.Error("time lost")
	}
}

func TestRoom(t *testing.T) {
	var b bytes.Buffer
	g := gzip.NewWriter(&b)
	w := tar.NewWriter(g)
	w.WriteHeader(&tar.Header{Name: "big", Typeflag: tar.TypeReg, Size: 5 << 20, Mode: 0o644})
	w.Write(make([]byte, 5<<20))
	w.Close()
	g.Close()
	if _, err := (Job{From: made(t, "a.tgz", b.Bytes()), Room: 1 << 20}).Extract(ctx, t.TempDir()); err != ErrSpace {
		t.Error("a small archive filled the disk", err)
	}
	if _, err := (Job{From: made(t, "a.zip", zipOf("0123456789")), Room: 5}).Extract(ctx, t.TempDir()); err != ErrSpace {
		t.Error(err)
	}
}

func TestDamagedAndStopped(t *testing.T) {
	b := zipOf("a", "b")
	for _, p := range []string{made(t, "a.zip", b[:len(b)-9]), made(t, "a.7z", b), made(t, "a.rar", b), made(t, "a.tar.gz", b), made(t, "a.tar.xz", b)} {
		if _, err := (Job{From: p, Room: 1e6}).Extract(ctx, t.TempDir()); err != ErrBroken {
			t.Error(p, err)
		}
	}
	off, stop := context.WithCancel(ctx)
	stop()
	if _, err := (Job{From: made(t, "a.zip", b), Room: 1e6}).Extract(off, t.TempDir()); err != context.Canceled {
		t.Error(err)
	}
}

func TestNames(t *testing.T) {
	d := t.TempDir()
	os.Mkdir(filepath.Join(d, "Photos"), 0o755)
	if p := Free(d, "Photos", ""); filepath.Base(p) != "Photos (2)" {
		t.Error(p)
	}
	if Base("x/a.tar.gz") != "a" || Base("a.b.zip") != "a.b" || Lift(d) != filepath.Join(d, "Photos") || dos("caf\x82") != "café" {
		t.Error("wrong")
	}
}

// The real programs make the archives; what comes out must be what went in.
func TestRealPrograms(t *testing.T) {
	if _, err := exec.LookPath("7z"); err != nil {
		t.Skip("7z is not here")
	}
	src := t.TempDir()
	os.MkdirAll(filepath.Join(src, "in", "deep er"), 0o755)
	want := map[string][]byte{"in/one.txt": []byte("one"), "in/deep er/zwei ü ග.txt": bytes.Repeat([]byte("two\n"), 90000), "in/empty": {}}
	for n, b := range want {
		os.WriteFile(filepath.Join(src, n), b, 0o644)
	}
	run := func(c ...string) {
		x := exec.Command(c[0], c[1:]...)
		x.Dir, x.Env = src, append(os.Environ(), "LC_ALL=C.UTF-8")
		if o, err := x.CombinedOutput(); err != nil {
			t.Skip(c, err, string(o))
		}
	}
	run("7z", "a", "plain.7z", "in")
	run("7z", "a", "-psecret", "locked.7z", "in")
	run("7z", "a", "-psecret", "-mhe=on", "hidden.7z", "in")
	run("7z", "a", "-tzip", "-psecret", "-mem=AES256", "aes.zip", "in")
	run("7z", "a", "-tzip", "-psecret", "-mem=AES128", "-mx0", "aesstore.zip", "in")
	run("7z", "a", "-tzip", "-psecret", "-mem=ZipCrypto", "old.zip", "in")
	run("zip", "-r", "-P", "secret", "old2.zip", "in")
	run("tar", "cJf", "a.tar.xz", "in")
	run("tar", "cjf", "a.tbz2", "in")
	run("rar", "a", "-r", "plain.rar", "in")
	run("rar", "a", "-r", "-psecret", "locked.rar", "in")
	run("rar", "a", "-r", "-hpsecret", "hidden.rar", "in")
	l, _ := filepath.Glob(filepath.Join(src, "*.*"))
	if len(l) != 12 {
		t.Fatal(l)
	}
	for _, p := range l {
		n := filepath.Base(p)
		secret := !strings.HasPrefix(n, "plain") && !strings.HasPrefix(n, "a.t")
		if secret {
			if _, err := (Job{From: p, Room: 1e9}).Extract(ctx, t.TempDir()); err != ErrPassword {
				t.Error(n, "without a password:", err)
			}
			if _, err := (Job{From: p, Password: "wrong", Room: 1e9}).Extract(ctx, t.TempDir()); err != ErrWrong {
				t.Error(n, "with a wrong password:", err)
			}
		}
		to, seen := t.TempDir(), int64(0)
		r, err := (Job{From: p, Password: map[bool]string{true: "secret"}[secret], Room: 1e9, Progress: func(d, _ int64) { seen = d }}).Extract(ctx, to)
		if err != nil || r.Files != 3 || seen != 360003 {
			t.Error(n, r, err, seen)
		}
		for f, b := range want {
			if got, _ := os.ReadFile(filepath.Join(to, f)); !bytes.Equal(got, b) {
				t.Error(n, f, len(got))
			}
		}
		if l, err := List(ctx, p, "", 2); err != nil || l.Locked != secret || !strings.HasPrefix(n, "hidden") && (l.Files != 3 || l.Size != 360003 || !l.More || len(l.Items) != 2) {
			t.Error(n, l, err)
		}
	}
	out := filepath.Join(src, "mine.zip")
	os.Symlink("/etc", filepath.Join(src, "in", "link"))
	if r, err := Zip(ctx, out, src, []string{"in", "plain.7z"}, nil); err != nil || r.Files != 4 || r.Links != 1 {
		t.Error(r, err)
	}
	if o, err := exec.Command("7z", "t", out).CombinedOutput(); err != nil {
		t.Error(string(o))
	}
	if _, err := Zip(ctx, out, src, []string{"in"}, nil); !errors.Is(err, fs.ErrExist) {
		t.Error("it wrote over a file", err)
	}
}

func FuzzZip(f *testing.F) {
	f.Add(zipOf("a", "b/c"))
	f.Fuzz(func(t *testing.T, b []byte) {
		to := t.TempDir()
		p := filepath.Join(to, "a.zip")
		os.WriteFile(p, b, 0o644)
		(Job{From: p, Password: "x", Room: 1 << 20}).Extract(ctx, filepath.Join(to, "out"))
	})
}

func TestOtherNames(t *testing.T) {
	d := t.TempDir()
	var tarred bytes.Buffer
	w := tar.NewWriter(&tarred)
	w.WriteHeader(&tar.Header{Name: "a.txt", Size: 2, Mode: 0o644, Typeflag: tar.TypeReg})
	w.Write([]byte("hi"))
	w.Close()
	var packed bytes.Buffer
	z, _ := zstd.NewWriter(&packed)
	z.Write(tarred.Bytes())
	z.Close()
	var zipped bytes.Buffer
	c := zip.NewWriter(&zipped)
	f, _ := c.Create("page1.jpg")
	f.Write([]byte("x"))
	c.Close()
	for name, data := range map[string][]byte{"p.tar.zst": packed.Bytes(), "comic.cbz": zipped.Bytes()} {
		p := filepath.Join(d, name)
		os.WriteFile(p, data, 0o644)
		if l, err := List(context.Background(), p, "", 10); err != nil || l.Files != 1 {
			t.Error(name, l, err)
		}
	}
	if Base("p.tar.zst") != "p" {
		t.Error(Base("p.tar.zst"))
	}
}
