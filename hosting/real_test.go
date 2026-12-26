package hosting

import (
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestReal runs every script with a real engine, in a home folder made for it, with made-up data. It downloads the
// images, so it only runs when asked: DUSKGRASS_REAL_HOSTING=files,sync,notes,media,photos go test ./hosting -run 'Real$' -v
// Run it on a throwaway machine only: it takes away containers with these names.
func TestReal(t *testing.T) {
	want := os.Getenv("DUSKGRASS_REAL_HOSTING")
	if want == "" {
		t.Skip("DUSKGRASS_REAL_HOSTING is not set")
	}
	home := t.TempDir()
	sh := func(op, id, arg string) string {
		x, err := Script(op, id, arg)
		if err != nil {
			t.Fatal(err)
		}
		c := exec.Command("sh", "-s")
		c.Env = append(os.Environ(), "HOME="+home, "DOCKER_CONFIG="+os.TempDir()+"/duskgrass-docker")
		c.Stdin = strings.NewReader(x)
		out, err := c.Output()
		if err != nil {
			t.Fatal(op, id, err, string(out))
		}
		return string(out)
	}
	done := func(op, id, arg string) string {
		s, _ := Find(id)
		out := sh(op, id, arg)
		_, pass, err := Outcome(s.Name, out)
		if err != nil {
			t.Fatal(op, id, err, out)
		}
		return pass
	}
	status := func(id string) Status {
		l, err := Read(sh(List, "", ""))
		if err != nil {
			t.Fatal(err)
		}
		return l[slices.IndexFunc(l, func(s Status) bool { return s.ID == id })]
	}
	get := func(s Service) error {
		r, err := (&http.Client{Timeout: 5 * time.Second}).Get("http://127.0.0.1:" + port(s) + "/")
		if err == nil {
			r.Body.Close()
		}
		return err
	}
	for _, id := range strings.Split(want, ",") {
		t.Run(id, func(t *testing.T) {
			s, _ := Find(id)
			defer func() { exec.Command("docker", "rm", "-f", "duskgrass-"+id).Run() }()
			pass := done(Add, id, "")
			if s.HasPassword() != (pass != "") {
				t.Fatal("password", pass)
			}
			if pass != "" && done(Password, id, "") != pass {
				t.Fatal("asked again, the password is another")
			}
			if err := get(s); err != nil {
				t.Fatal(err)
			}
			// on a network of its own, so that other containers on the server can't reach it
			if n, _ := exec.Command("docker", "inspect", "-f", "{{range $k, $v := .NetworkSettings.Networks}}{{$k}}{{end}}", "duskgrass-"+id).Output(); strings.TrimSpace(string(n)) != "duskgrass-"+id {
				t.Fatal("networks: " + string(n))
			}
			// only this machine's own loopback address
			if ip := outside(); ip != "" {
				if c, err := net.DialTimeout("tcp", ip+":"+port(s), time.Second); err == nil {
					c.Close()
					t.Fatal("answers on " + ip)
				}
			}
			if id == "files" {
				login := func(p string) int {
					q, _ := http.NewRequest("POST", "http://127.0.0.1:18401/api/auth/login?username=admin", nil)
					q.Header.Set("X-Password", p)
					r, err := http.DefaultClient.Do(q)
					if err != nil {
						t.Fatal(err)
					}
					r.Body.Close()
					return r.StatusCode
				}
				if login(pass) != 200 || login("admin") == 200 {
					t.Fatal("sign-in", login(pass), login("admin"))
				}
			}
			if id == "sync" {
				x, _ := os.ReadFile(home + "/duskgrass-services/sync/data/config/config.xml")
				for _, k := range []string{"globalAnnounceEnabled", "localAnnounceEnabled", "relaysEnabled", "natEnabled"} {
					if !strings.Contains(string(x), "<"+k+">false</"+k+">") {
						t.Fatal(k, "is not off")
					}
				}
				if c, err := net.DialTimeout("tcp", "127.0.0.1:22000", time.Second); err == nil {
					c.Close()
					t.Fatal("the sync port is open before it was asked for")
				}
				done(Reach, id, "")
				c, err := net.DialTimeout("tcp", "127.0.0.1:22000", time.Second)
				if err != nil || !status(id).Reach {
					t.Fatal("the sync port did not open", err)
				}
				c.Close()
				done(Unreach, id, "")
				if status(id).Reach {
					t.Fatal("still open")
				}
			}
			if id == "office" {
				sign := func(p string) int {
					q, _ := http.NewRequest("GET", "http://127.0.0.1:"+port(s)+"/", nil)
					if p != "" {
						q.SetBasicAuth("duskgrass", p)
					}
					r, err := http.DefaultClient.Do(q)
					if err != nil {
						t.Fatal(err)
					}
					r.Body.Close()
					return r.StatusCode
				}
				if sign(pass) != 200 || sign("") != 401 || sign("wrong") != 401 {
					t.Fatal("sign-in", sign(pass), sign(""))
				}
				if os.Getenv("DUSKGRASS_WINDOW") != "" { // a person's part: open it, write, save, bring the file back
					c := exec.Command("node", os.Getenv("DUSKGRASS_WINDOW"), "http://127.0.0.1:"+port(s)+"/", pass, home+"/duskgrass-services/office/files")
					out, err := c.CombinedOutput()
					t.Log(string(out))
					if err != nil {
						t.Fatal(err)
					}
				}
			}
			folder := home + "/duskgrass-services/" + id + "/"
			mark := folder + "data/made-up.txt"
			if err := os.WriteFile(mark, []byte("first"), 0o600); err != nil {
				t.Fatal(err)
			}
			if os.Getuid() == 0 {
				os.Chown(mark, 1000, 1000) // as a file the service itself made would be
			}
			if strings.Contains(s.kept, "files") { // something of the person's own, which a restore has to bring back
				os.WriteFile(folder+"files/picture.txt", []byte("made up"), 0o644)
			}
			done(Backup, id, "")
			st := status(id)
			if st.State != "running" || len(st.Backups) != 1 {
				t.Fatalf("%+v", st)
			}
			os.WriteFile(mark, []byte("second"), 0o600)
			if strings.Contains(s.kept, "files") {
				os.Remove(folder + "files/picture.txt")
			}
			done(Restore, id, st.Backups[0])
			if b, _ := os.ReadFile(mark); string(b) != "first" {
				t.Fatal("restored " + string(b))
			}
			if b, _ := os.ReadFile(folder + "files/picture.txt"); strings.Contains(s.kept, "files") && string(b) != "made up" {
				t.Fatal("the person's file did not come back: " + string(b))
			}
			if err := get(s); err != nil && !waits(get, s) {
				t.Fatal("does not answer after a restore", err)
			}
			copied := exec.Command("tar", "-tz")
			copied.Stdin = strings.NewReader(sh(Fetch, id, st.Backups[0]))
			if l, err := copied.Output(); err != nil || !strings.Contains(string(l), "data/made-up.txt") {
				t.Fatal("the copy for this PC does not open", err, string(l))
			}
			if n := len(status(id).Backups); n != 2 {
				t.Fatal("no backup from before the restore", n)
			}
			done(Update, id, "")
			if id == "notes" {
				updates(t, s, sh, mark)
			}
			done(Stop, id, "")
			if status(id).State != "exited" || get(s) == nil {
				t.Fatal("did not stop")
			}
			done(Start, id, "")
			night(t, id, folder, sh, done, status)
			if _, _, err := Outcome(s.Name, sh(Delete, id, "")); err == nil {
				t.Fatal("deleted while it was there")
			}
			done(Remove, id, "")
			if status(id).State != "kept" {
				t.Fatal(status(id).State)
			}
			done(Add, id, "") // and what it kept is used again
			if b, _ := os.ReadFile(mark); string(b) != "first" {
				t.Fatal("lost by removing")
			}
			done(Remove, id, "")
			done(Delete, id, "")
			if status(id).State != "none" {
				t.Fatal(status(id).State)
			}
		})
	}
}

func port(s Service) string { return strconv.Itoa(s.Port) }

func waits(get func(Service) error, s Service) bool {
	for range 60 {
		if get(s) == nil {
			return true
		}
		time.Sleep(time.Second)
	}
	return false
}

// TestRealCron lets the machine's own cron run the nightly backup, a minute from now, and then puts a file back from it.
// It changes this account's crontab: DUSKGRASS_REAL_CRON=1 go test ./hosting -run RealCron -v, on a throwaway machine only.
func TestRealCron(t *testing.T) {
	if os.Getenv("DUSKGRASS_REAL_CRON") == "" {
		t.Skip("DUSKGRASS_REAL_CRON is not set")
	}
	home, err := os.UserHomeDir() // cron gives the script the account's own home
	if err != nil {
		t.Fatal(err)
	}
	s, _ := Find("notes")
	sh := func(x string) string {
		c := exec.Command("sh", "-s")
		c.Stdin = strings.NewReader(x)
		out, err := c.Output()
		if err != nil {
			t.Fatal(err, string(out))
		}
		return string(out)
	}
	do := func(op, arg string) {
		x, err := Script(op, s.ID, arg)
		if err != nil {
			t.Fatal(err)
		}
		out := sh(x)
		if _, _, err := Outcome(s.Name, out); err != nil {
			t.Fatal(op, err, out)
		}
	}
	folder := home + "/duskgrass-services/notes/"
	if _, err := os.Stat(folder); err == nil {
		t.Fatal("there is a notes service here already; this is not a throwaway machine")
	}
	defer func() { do(Remove, ""); do(Delete, "") }()
	do(Add, "")
	write := func(v string) {
		os.WriteFile(folder+"data/made-up.txt", []byte(v), 0o600)
		if os.Getuid() == 0 {
			os.Chown(folder+"data/made-up.txt", 1000, 1000)
		}
	}
	write("as it was at night")
	do(Timed, "")
	// the line that Timed wrote, moved from three in the night to a minute from now
	at := time.Now().Add(70 * time.Second)
	sh("crontab -l | sed 's|^[0-9]* 3 \\(.*# duskgrass notes\\)$|" + at.Format("4 15") + " \\1|' | crontab -")
	var st Status
	for end := time.Now().Add(4 * time.Minute); st.Night == "" || st.Night == "new"; time.Sleep(5 * time.Second) {
		if time.Now().After(end) {
			t.Fatal("cron did not run it")
		}
		x, _ := Script(List, "", "")
		l, err := Read(sh(x))
		if err != nil {
			t.Fatal(err)
		}
		st = l[slices.IndexFunc(l, func(x Status) bool { return x.ID == s.ID })]
	}
	if st.Night != "ok" || len(st.Backups) != 1 || !strings.Contains(st.Backups[0], "-timed-") {
		t.Fatalf("%+v", st)
	}
	write("spoiled the next day")
	do(Restore, st.Backups[0])
	if b, _ := os.ReadFile(folder + "data/made-up.txt"); string(b) != "as it was at night" {
		t.Fatal("restored " + string(b))
	}
	t.Log("cron made", st.Backups[0], "and it was restored")
}

// night turns the nightly backup on, runs the very script cron would, many nights over, and turns it off again. The
// account's crontab is a stand-in here, so that no real one is touched; TestRealCron uses the real timer.
func night(t *testing.T, id, folder string, sh func(op, id, arg string) string, done func(op, id, arg string) string, status func(string) Status) {
	shim := t.TempDir()
	tab := shim + "/tab"
	os.WriteFile(shim+"/crontab", []byte("#!/bin/sh\nif [ \"$1\" = -l ]; then [ -e "+tab+" ] && cat "+tab+" || { echo 'no crontab for you' >&2; exit 1; }; else cat > "+tab+"; fi\n"), 0o755)
	os.WriteFile(shim+"/pgrep", []byte("#!/bin/sh\nexit 0\n"), 0o755)
	t.Setenv("PATH", shim+":"+os.Getenv("PATH"))
	const theirs = "5 4 * * * /home/shop/backup.sh"
	os.WriteFile(tab, []byte("# the shop\n\n"+theirs+"\n"), 0o600)
	done(Timed, id, "")
	done(Timed, id, "") // twice is once
	b, _ := os.ReadFile(tab)
	if !status(id).Timed || !strings.HasPrefix(string(b), "# the shop\n\n"+theirs+"\n") || strings.Count(string(b), "# duskgrass "+id) != 1 {
		t.Fatal("crontab: " + string(b))
	}
	run := func() {
		c := exec.Command("sh", folder+"timed.sh")
		c.Env = append(os.Environ(), "HOME="+strings.TrimSuffix(folder, "/duskgrass-services/"+id+"/"), "DOCKER_CONFIG="+os.TempDir()+"/duskgrass-docker") // cron gives it the account's own
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	for range 3 {
		run()
	}
	st := status(id)
	timed := 0
	for _, n := range st.Backups {
		if strings.Contains(n, "-timed-") {
			timed++
		}
	}
	// three on one day leave that day's newest, and restic also holds on to the oldest there is until the days fill up.
	// The ones made by hand or before a change are all still there.
	if st.Night != "ok" || st.NightAt == "" || timed < 1 || timed > 2 || len(st.Backups) < timed+2 || st.State != "running" {
		t.Fatalf("%+v", st)
	}
	// a restart of the server in the middle of a run leaves both locks behind; the next run goes ahead anyway
	lock := filepath.Dir(strings.TrimSuffix(folder, "/")) + "/." + id + ".lock"
	os.Mkdir(lock, 0o755)
	os.WriteFile(lock+".boot", []byte("an earlier start"), 0o644)
	before := status(id).NightAt
	time.Sleep(time.Second)
	run()
	if st := status(id); st.Night != "ok" || st.NightAt == before {
		t.Fatalf("after a restart: %+v", st)
	}
	os.Chmod(folder+"backups/repo/config", 0o600) // restic writes it read-only
	if err := os.WriteFile(folder+"backups/repo/config", []byte("spoiled"), 0o600); err != nil {
		t.Fatal(err)
	}
	run()
	if st := status(id); st.Night == "ok" || st.State != "running" {
		t.Fatalf("a spoiled repository was not noticed: %+v", st)
	}
	os.RemoveAll(folder + "backups/repo")
	run()
	done(Untimed, id, "")
	b, _ = os.ReadFile(tab)
	if status(id).Timed || string(b) != "# the shop\n\n"+theirs+"\n" {
		t.Fatal("crontab after: " + string(b))
	}
}

// updates gives Update a newer image that works and then one that does not, both made here. A stand-in for docker
// leaves out the download, which would put the real one back.
func updates(t *testing.T, s Service, sh func(op, id, arg string) string, mark string) {
	real, err := exec.LookPath("docker")
	if err != nil {
		t.Fatal(err)
	}
	shim := t.TempDir()
	os.WriteFile(shim+"/docker", []byte("#!/bin/sh\n[ \"$1\" = pull ] && exit 0\nexec "+real+" \"$@\"\n"), 0o755)
	t.Setenv("PATH", shim+":"+os.Getenv("PATH"))
	docker := func(in string, args ...string) string {
		c := exec.Command(real, args...)
		c.Stdin = strings.NewReader(in)
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatal(args, string(out))
		}
		return strings.TrimSpace(string(out))
	}
	id := func(ref string) string { return docker("", "image", "inspect", "-f", "{{.Id}}", ref) }
	running := func() string { return docker("", "inspect", "-f", "{{.Image}}", "duskgrass-"+s.ID) }
	first := id(s.Image)
	docker("", "tag", s.Image, "duskgrass-test/original")
	defer docker("", "tag", "duskgrass-test/original", s.Image)
	docker("FROM duskgrass-test/original\nLABEL newer=yes\n", "build", "-t", s.Image, "-")
	newer := id(s.Image)
	if said, _, err := Outcome(s.Name, sh(Update, s.ID, "")); err != nil || running() != newer || newer == first {
		t.Fatal("a newer one was not taken", said, err)
	}
	docker("FROM duskgrass-test/original\nENTRYPOINT [\"/bin/false\"]\n", "build", "-t", s.Image, "-")
	_, _, err = Outcome(s.Name, sh(Update, s.ID, ""))
	if err == nil || !strings.Contains(err.Error(), "old one is back") || running() != newer {
		t.Fatal("a broken one was not taken back", err)
	}
	if b, _ := os.ReadFile(mark); string(b) != "first" {
		t.Fatal("the data did not come back")
	}
}

// outside is an address of this machine that others could use.
func outside() string {
	l, _ := net.InterfaceAddrs()
	for _, a := range l {
		if n, ok := a.(*net.IPNet); ok && !n.IP.IsLoopback() && n.IP.To4() != nil {
			return n.IP.String()
		}
	}
	return ""
}
