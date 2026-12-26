// Package projects runs the owner's projects, each in a container of its own, from the project's dev container file
// (containers.dev). The same file works on Windows, where the container runs inside WSL, and on Linux.
//
// A project's file is information, not an order: only a few of its fields are used, the ones that could reach outside
// the container are refused, and what it would run is shown before it runs. A project's ports answer on this PC only.
package projects

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Project is what Duskgrass takes from a project's file.
type Project struct {
	Name, Dir string
	Image     string
	Ports     []int
	Start     string // run inside the container once it is up
}

var (
	nameRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,60}$`)
	imageRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._/:@-]{0,200}$`)
)

// refused are fields that hand the container something of the PC, or that need more than is built yet.
var refused = []string{"runArgs", "mounts", "workspaceMount", "privileged", "capAdd", "securityOpt", "initializeCommand",
	"build", "dockerFile", "dockerComposeFile", "features"}

func file(dir string) string { return filepath.Join(dir, ".devcontainer", "devcontainer.json") }

// Names are the projects under root: the folders that have a dev container file.
func Names(root string) (l []string) {
	es, _ := os.ReadDir(root)
	for _, e := range es {
		if _, err := os.Stat(file(filepath.Join(root, e.Name()))); err == nil && e.IsDir() && nameRe.MatchString(e.Name()) {
			l = append(l, e.Name())
		}
	}
	return l
}

// Read reads the project called name under root. The name has to be one of Names.
func Read(root, name string) (p Project, err error) {
	i := slices.IndexFunc(Names(root), func(n string) bool { return strings.EqualFold(n, strings.TrimSpace(name)) })
	if i < 0 {
		return p, errors.New("No project has that name")
	}
	p.Name = Names(root)[i]
	p.Dir = filepath.Join(root, p.Name)
	f, err := os.Open(file(p.Dir))
	if err != nil {
		return p, err
	}
	defer f.Close()
	if s, err := f.Stat(); err != nil || s.Size() > 64<<10 {
		return p, errors.New("Its dev container file is too big")
	}
	b, err := os.ReadFile(file(p.Dir))
	if err != nil {
		return p, err
	}
	var all map[string]json.RawMessage
	if json.Unmarshal(plainJSON(b), &all) != nil {
		return p, errors.New("Its dev container file can't be read")
	}
	for _, k := range refused {
		if _, has := all[k]; has {
			return p, fmt.Errorf("Its dev container file asks for %q, which Duskgrass does not allow yet", k)
		}
	}
	json.Unmarshal(all["image"], &p.Image)
	if !imageRe.MatchString(p.Image) {
		return p, errors.New("Its dev container file names no image Duskgrass can use")
	}
	if v, has := all["forwardPorts"]; has {
		if json.Unmarshal(v, &p.Ports) != nil || len(p.Ports) > 8 || slices.ContainsFunc(p.Ports, func(n int) bool { return n < 1024 || n > 65535 }) {
			return p, errors.New("Its ports must be up to eight numbers from 1024")
		}
	}
	if v, has := all["postStartCommand"]; has {
		if json.Unmarshal(v, &p.Start) != nil || len(p.Start) > 400 || strings.ContainsAny(p.Start, "\n\r") {
			return p, errors.New("Its start command must be one short line of text")
		}
	}
	return p, nil
}

// plainJSON takes out what a dev container file may have and JSON may not: comments, and a comma before a closing mark.
func plainJSON(b []byte) []byte {
	out := make([]byte, 0, len(b))
	text := false
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch {
		case text:
			out = append(out, c)
			if c == '\\' && i+1 < len(b) {
				i++
				out = append(out, b[i])
			} else if c == '"' {
				text = false
			}
		case c == '"':
			text = true
			out = append(out, c)
		case c == '/' && i+1 < len(b) && b[i+1] == '/':
			for i+1 < len(b) && b[i+1] != '\n' {
				i++
			}
		case c == '/' && i+1 < len(b) && b[i+1] == '*':
			for i += 2; i+1 < len(b) && !(b[i] == '*' && b[i+1] == '/'); i++ {
			}
			i++
		case c == '}' || c == ']':
			for k := len(out) - 1; k >= 0; k-- {
				if strings.IndexByte(" \t\r\n", out[k]) < 0 {
					if out[k] == ',' {
						out[k] = ' '
					}
					break
				}
			}
			out = append(out, c)
		default:
			out = append(out, c)
		}
	}
	return out
}

// Engine is Podman, or Docker, which takes the same commands.
type Engine struct {
	Argv []string // how it is called: {"podman"} on Linux, {"wsl.exe", "--exec", "podman"} on Windows
	// Path turns a folder into the engine's own name for it.
	Path func(string) string
	Run  func(ctx context.Context, argv []string) ([]byte, error)
}

// WSLPath is a Windows folder as Linux inside WSL sees it.
func WSLPath(p string) string {
	if len(p) > 2 && p[1] == ':' {
		return "/mnt/" + strings.ToLower(p[:1]) + strings.ReplaceAll(p[2:], `\`, "/")
	}
	return p
}

const label = "duskgrass=project"

func holder(name string) string { return "duskgrass-" + name }

func (e Engine) call(ctx context.Context, args ...string) ([]byte, error) {
	return e.Run(ctx, append(slices.Clone(e.Argv), args...))
}

// HasImage says whether the project's image is already here. When it isn't, getting it is a download, so it is asked.
func (e Engine) HasImage(ctx context.Context, p Project) bool {
	_, err := e.call(ctx, "image", "inspect", p.Image)
	return err == nil
}

// Pull downloads the project's image.
func (e Engine) Pull(ctx context.Context, p Project) error {
	if _, err := e.call(ctx, "pull", p.Image); err != nil {
		return errors.New("The image could not be downloaded")
	}
	return nil
}

// upArgs is the container a project gets: its own folder and nothing else of the PC, ports on this PC only, no way to
// gain rights, and a cap on memory.
func (e Engine) upArgs(p Project) ([]string, error) {
	dir := p.Dir
	if e.Path != nil {
		dir = e.Path(dir)
	}
	if strings.ContainsAny(dir, ",\"") {
		return nil, errors.New("The project's folder has a comma or a quote in its path")
	}
	inside := "/workspaces/" + p.Name
	a := []string{"run", "-d", "--name", holder(p.Name), "--label", label, "--pull=never",
		"--security-opt", "no-new-privileges", "--memory", "4g",
		"--mount", "type=bind,src=" + dir + ",dst=" + inside, "-w", inside}
	for _, n := range p.Ports {
		a = append(a, "-p", fmt.Sprintf("127.0.0.1:%d:%d", n, n))
	}
	return append(a, p.Image, "sleep", "infinity"), nil
}

// Up starts the project. One that is already up is left as it is.
func (e Engine) Up(ctx context.Context, p Project) error {
	if slices.Contains(e.Running(ctx), p.Name) {
		return nil
	}
	a, err := e.upArgs(p)
	if err != nil {
		return err
	}
	e.call(ctx, "rm", "-f", holder(p.Name)) // what is left of an earlier run
	if _, err := e.call(ctx, a...); err != nil {
		return errors.New("The project's container did not start")
	}
	if p.Start != "" {
		if _, err := e.call(ctx, "exec", "-d", holder(p.Name), "sh", "-c", p.Start); err != nil {
			e.Down(ctx, p.Name)
			return errors.New("The project's start command did not run")
		}
	}
	return nil
}

// Down stops the project and takes its container away. Its folder keeps the work.
func (e Engine) Down(ctx context.Context, name string) error {
	if !slices.Contains(e.Running(ctx), name) {
		return errors.New("That project is not running")
	}
	if _, err := e.call(ctx, "rm", "-f", holder(name)); err != nil {
		return errors.New("It could not be stopped")
	}
	return nil
}

// Running are the projects that are up.
func (e Engine) Running(ctx context.Context) (l []string) {
	out, err := e.call(ctx, "ps", "--filter", "label="+label, "--format", "{{.Names}}")
	if err != nil {
		return nil
	}
	for _, s := range strings.Fields(string(out)) {
		if n, ok := strings.CutPrefix(s, "duskgrass-"); ok {
			l = append(l, n)
		}
	}
	return l
}
