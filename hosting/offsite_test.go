package hosting

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func hashOf(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

func tarOf(files map[string]string, order []string) *bytes.Buffer {
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	for _, n := range order {
		w.WriteHeader(&tar.Header{Name: n, Mode: 0o600, Size: int64(len(files[n])), Typeflag: tar.TypeReg})
		w.Write([]byte(files[n]))
	}
	w.Close()
	return &b
}

// A copy takes only whole files that are what their names say, only ones it asked for, and keeps an older repository.
func TestCopy(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "notes-backups")
	data := "repo/data/" + hashOf("made up")[:2] + "/" + hashOf("made up")
	snap := "repo/snapshots/" + hashOf("a snapshot")
	files := map[string]string{"repo/config": "cfg", "key": "k", data: "made up", snap: "a snapshot"}
	s := Store{Files: map[string]int64{}, Config: hashOf("cfg"), Newest: "20261224-031000-timed-0123abcd"}
	for n, v := range files {
		s.Files[n] = int64(len(v))
	}
	names, size := s.Missing(dir)
	if len(names) != 4 || size != int64(len("cfgkmade upa snapshot")) {
		t.Fatal(names, size)
	}
	damaged := map[string]string{"repo/config": "cfg", "key": "k", data: "made uq", snap: "a snapshot"}
	if s.Unpack(dir, tarOf(damaged, names), names, nil) == nil {
		t.Fatal("a damaged file was taken")
	}
	if s.Settle(dir) == nil || Copied(dir) != "" {
		t.Fatal("an unfinished copy counts")
	}
	if s.Unpack(dir, tarOf(files, names[:2]), names, nil) == nil {
		t.Fatal("a cut off copy was taken")
	}
	if s.Unpack(dir, tarOf(map[string]string{"../evil": "x"}, []string{"../evil"}), names, nil) == nil {
		t.Fatal("an unasked name was taken")
	}
	missing, _ := s.Missing(dir)
	if err := s.Unpack(dir, tarOf(files, missing), missing, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.Settle(dir); err != nil || Copied(dir) != s.Newest {
		t.Fatal(err, Copied(dir))
	}
	if again, _ := s.Missing(dir); len(again) != 1 || again[0] != "key" {
		t.Fatal("fetched again: ", again)
	}
	// an answer with nothing in it takes nothing away
	if err := (Store{Files: map[string]int64{}}).Settle(dir); err != nil || Copied(dir) != s.Newest {
		t.Fatal(err)
	}
	// what the server no longer keeps goes
	delete(s.Files, snap)
	if err := s.Settle(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(snap))); err == nil {
		t.Fatal("kept what the server dropped")
	}
	os.WriteFile(filepath.Join(dir, filepath.FromSlash(data)), []byte("made uq"), 0o600)
	if bad, err := Verify(dir); bad != 1 || err != nil || Copied(dir) != "" {
		t.Fatal(bad, err, Copied(dir))
	}
	// another repository on the server does not take this one's place
	s.Config = hashOf("another")
	if err := s.Begin(dir, time.Now()); err != nil {
		t.Fatal(err)
	}
	if l, _ := filepath.Glob(dir + "-earlier-*"); len(l) != 1 {
		t.Fatal("the earlier copy was not kept aside", l)
	}
	if _, err := Script(Take, "notes", "repo/config; rm -rf /"); err == nil {
		t.Fatal("a name that is a command")
	}
	if _, err := ReadStore("host file 3 key\n"); err == nil {
		t.Fatal("half an answer was believed")
	}
}

// TestRealOffsite copies a real service's backups to "this PC", loses the server's folder, gives the copy back and puts
// the service as it was: DUSKGRASS_REAL_OFFSITE=notes go test ./hosting -run RealOffsite -v, on a throwaway machine only.
func TestRealOffsite(t *testing.T) {
	id := os.Getenv("DUSKGRASS_REAL_OFFSITE")
	if id == "" {
		t.Skip("DUSKGRASS_REAL_OFFSITE is not set")
	}
	s, _ := Find(id)
	home, pc := t.TempDir(), filepath.Join(t.TempDir(), id+"-backups")
	env := append(os.Environ(), "HOME="+home, "DOCKER_CONFIG="+os.TempDir()+"/duskgrass-docker")
	sh := func(x string) []byte {
		c := exec.Command("sh", "-s")
		c.Env, c.Stdin = env, strings.NewReader(x)
		out, err := c.Output()
		if err != nil {
			t.Fatal(err, string(out))
		}
		return out
	}
	do := func(op, arg string) {
		x, err := Script(op, id, arg)
		if err != nil {
			t.Fatal(err)
		}
		out := sh(x)
		if _, _, err := Outcome(s.Name, string(out)); err != nil {
			t.Fatal(op, err, string(out))
		}
	}
	defer exec.Command("docker", "rm", "-f", "duskgrass-"+id).Run()
	folder := home + "/duskgrass-services/" + id + "/"
	write := func(p, v string) {
		if err := os.WriteFile(folder+p, []byte(v), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mirror := func() (Store, []string, int64) {
		x, _ := Script(Holds, id, "")
		st, err := ReadStore(string(sh(x)))
		if err != nil {
			t.Fatal(err)
		}
		if err := st.Begin(pc, time.Now()); err != nil {
			t.Fatal(err)
		}
		names, size := st.Missing(pc)
		x, err = Script(Take, id, strings.Join(names, "\n"))
		if err != nil {
			t.Fatal(err)
		}
		if err := st.Unpack(pc, bytes.NewReader(sh(x)), names, nil); err != nil {
			t.Fatal(err)
		}
		if err := st.Settle(pc); err != nil {
			t.Fatal(err)
		}
		return st, names, size
	}
	do(Add, "")
	write("data/made-up.txt", "first night")
	do(Backup, "")
	_, first, all := mirror()
	write("data/made-up.txt", "second night")
	do(Backup, "")
	st, second, more := mirror()
	t.Logf("first copy %d files, %d bytes; next one %d files, %d bytes", len(first), all, len(second), more)
	if more >= all/2 || Copied(pc) != st.Newest {
		t.Fatal("the second copy was not only what changed", more, all, Copied(pc))
	}
	if bad, err := Verify(pc); bad != 0 || err != nil {
		t.Fatal(bad, err)
	}
	// the server is lost
	do(Remove, "")
	do(Delete, "")
	cmd, _ := GiveCommand(id)
	give := func() error {
		var b bytes.Buffer
		if err := Pack(pc, &b); err != nil {
			t.Fatal(err)
		}
		c := exec.Command("sh", "-c", cmd)
		c.Env, c.Stdin = env, &b
		return c.Run()
	}
	if err := give(); err != nil {
		t.Fatal(err)
	}
	do(PutBack, "")
	if give() == nil {
		t.Fatal("given again over backups that are there")
	}
	do(Add, "")
	write("data/made-up.txt", "on the new server")
	do(Restore, st.Newest)
	if b, _ := os.ReadFile(folder + "data/made-up.txt"); string(b) != "second night" {
		t.Fatal("restored " + string(b))
	}
	do(Remove, "")
	do(Delete, "")
}
