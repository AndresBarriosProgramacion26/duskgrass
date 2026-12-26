package projects

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func project(t *testing.T, root, name, text string) {
	d := filepath.Join(root, name, ".devcontainer")
	os.MkdirAll(d, 0o755)
	if err := os.WriteFile(filepath.Join(d, "devcontainer.json"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRead(t *testing.T) {
	root := t.TempDir()
	project(t, root, "site", `{
		// comments and a last comma are allowed
		"image": "alpine:3", /* this too */
		"forwardPorts": [8123],
		"postStartCommand": "echo \"// not a comment\"",
	}`)
	p, err := Read(root, "SITE")
	if err != nil || p.Name != "site" || p.Image != "alpine:3" || !slices.Equal(p.Ports, []int{8123}) || p.Start != `echo "// not a comment"` {
		t.Fatalf("%+v %v", p, err)
	}
	for name, text := range map[string]string{
		"rights": `{"image":"alpine","privileged":true}`,
		"mount":  `{"image":"alpine","mounts":["source=/,target=/host,type=bind"]}`,
		"args":   `{"image":"alpine","runArgs":["--privileged"]}`,
		"option": `{"image":"--privileged"}`,
		"low":    `{"image":"alpine","forwardPorts":[22]}`,
		"lines":  `{"image":"alpine","postStartCommand":"a\nb"}`,
		"none":   `{}`,
	} {
		project(t, root, name, text)
		if _, err := Read(root, name); err == nil {
			t.Error(name, "was accepted")
		}
	}
	if _, err := Read(root, "../site"); err == nil {
		t.Error("a path is not a name")
	}
}

func TestContainer(t *testing.T) {
	var ran []string
	e := Engine{Argv: []string{"wsl.exe", "--exec", "podman"}, Path: WSLPath, Run: func(_ context.Context, a []string) ([]byte, error) {
		ran = append(ran, strings.Join(a, " "))
		return nil, nil
	}}
	p := Project{Name: "site", Dir: `C:\Users\someone\Projects\site`, Image: "alpine", Ports: []int{8123}, Start: "serve"}
	if err := e.Up(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	all := strings.Join(ran, "\n")
	for _, want := range []string{"wsl.exe --exec podman run -d", "src=/mnt/c/Users/someone/Projects/site,dst=/workspaces/site",
		"-p 127.0.0.1:8123:8123", "no-new-privileges", "--pull=never", "exec -d duskgrass-site sh -c serve"} {
		if !strings.Contains(all, want) {
			t.Error("missing", want, "in", all)
		}
	}
}

// With DUSKGRASS_REAL_ENGINE set to podman or docker, a real project is developed and hosted: its container is started,
// its page answers on this PC, a file made inside shows outside, and nothing is left running.
func TestRealProject(t *testing.T) {
	engine := os.Getenv("DUSKGRASS_REAL_ENGINE")
	if engine == "" {
		t.Skip("set DUSKGRASS_REAL_ENGINE")
	}
	ctx := context.Background()
	root := t.TempDir()
	project(t, root, "proof", `{"image":"python:3-alpine","forwardPorts":[8123],
		"postStartCommand":"uname -sr > made-inside.txt; python -m http.server 8123"}`)
	p, err := Read(root, "proof")
	if err != nil {
		t.Fatal(err)
	}
	e := Engine{Argv: []string{engine}, Run: Command}
	if !e.HasImage(ctx, p) {
		if err := e.Pull(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	began := time.Now()
	if err := e.Up(ctx, p); err != nil {
		t.Fatal(err)
	}
	defer e.Down(ctx, p.Name)
	var page []byte
	for time.Since(began) < 15*time.Second {
		if r, err := http.Get("http://127.0.0.1:8123/made-inside.txt"); err == nil {
			page, _ = io.ReadAll(r.Body)
			r.Body.Close()
			if r.StatusCode == 200 && len(page) > 0 {
				break
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Logf("served %q after %v", page, time.Since(began).Round(10*time.Millisecond))
	if !strings.HasPrefix(string(page), "Linux") {
		t.Fatal("its page did not answer")
	}
	mem, _ := Command(ctx, []string{engine, "stats", "--no-stream", "--format", "{{.MemUsage}}", "duskgrass-proof"})
	t.Logf("memory: %s", strings.TrimSpace(string(mem)))
	if _, err := os.Stat(filepath.Join(p.Dir, "made-inside.txt")); err != nil {
		t.Error("the file made inside is not in the project's folder")
	}
	if !slices.Contains(e.Running(ctx), "proof") {
		t.Error("not listed as running")
	}
	if err := e.Down(ctx, "proof"); err != nil || slices.Contains(e.Running(ctx), "proof") {
		t.Error("still running", err)
	}
}

func TestWSLOnlyWhenInstalled(t *testing.T) {
	d := t.TempDir()
	if p, ok := WSL(d); ok {
		t.Fatal("no WSL, yet got", p)
	}
	if _, ok := WSL(""); ok {
		t.Fatal("no Program Files, yet found")
	}
	os.Mkdir(filepath.Join(d, "WSL"), 0o755)
	os.WriteFile(filepath.Join(d, "WSL", "wsl.exe"), nil, 0o755)
	if p, ok := WSL(d); !ok || p != filepath.Join(d, "WSL", "wsl.exe") {
		t.Fatal(p, ok)
	}
}
