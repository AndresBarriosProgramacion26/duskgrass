// Package draw makes pictures from words with a model that runs on this PC: FLUX.2 klein 4B (Apache 2.0) through
// stable-diffusion.cpp (MIT). The runner is one process for each picture, so nothing stays loaded between pictures.
package draw

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"field/fetch"
)

// File is one thing that is downloaded once. The address names one fixed version and Sum is what it must hold.
type File struct {
	Name, URL, Sum string
	Size           int64
}

const hf = "https://huggingface.co/"

// Files are everything a picture needs. The runner is the Vulkan build: it needs no other download for the graphics card.
var Files = []File{
	{"runner.zip", "https://github.com/leejet/stable-diffusion.cpp/releases/download/master-1265-7138cbe/sd-master-7138cbe-bin-win-vulkan-x64.zip", "d9201c468ebd4516540d4ba144aa06dd44c037b2cea5d19efd43a94e64596d9f", 32737141},
	{"picture.gguf", hf + "leejet/FLUX.2-klein-4B-GGUF/resolve/3b1f5a9dc3abb32238b053aeb3d823c30afdacbd/flux-2-klein-4b-Q4_0.gguf", "d1023499ef3f2f82ff7c50e6778495195c1b6cc34835741778868428111f9ff4", 2460378560},
	{"words.gguf", hf + "unsloth/Qwen3-4B-GGUF/resolve/22c9fc8a8c7700b76a1789366280a6a5a1ad1120/Qwen3-4B-Q4_K_M.gguf", "f6f851777709861056efcdad3af01da38b31223a3ba26e61a4f8bf3a2195813a", 2497281312},
	{"vae.safetensors", hf + "black-forest-labs/FLUX.2-klein-4B/resolve/e7b7dc27f91deacad38e78976d1f2b499d76a294/vae/diffusion_pytorch_model.safetensors", "ca70d2202afe6415bdbcb8793ba8cd99fd159cfe6192381504d6c4d3036e0f04", 168120878},
}

// Runner is the program that draws, inside the folder of the files.
func Runner(dir string) string { return filepath.Join(dir, "runner", "sd-cli.exe") }

// there is true for a file that was downloaded and checked: it only gets its name after that.
func there(dir string, f File) bool {
	if f.Name == "runner.zip" {
		_, err := os.Stat(Runner(dir))
		return err == nil
	}
	i, err := os.Stat(filepath.Join(dir, f.Name))
	return err == nil && i.Size() == f.Size
}

// Missing lists what is still to be downloaded and how large it is together.
func Missing(dir string, files []File) (l []File, size int64) {
	for _, f := range files {
		if !there(dir, f) {
			l, size = append(l, f), size+f.Size
		}
	}
	return l, size
}

var ErrWrong = errors.New("A download did not hold what it should, so it was thrown away. Try again")

// Get downloads what is missing into the manager's folder. A stopped download carries on where it was.
func Get(ctx context.Context, m *fetch.Manager, files []File, progress func(done, total int64)) error {
	l, total := Missing(m.Dir, files)
	done := int64(0)
	for _, f := range l {
		got, err := m.Get(ctx, f.URL, func(d, _ int64) { progress(done+d, total) })
		if err != nil {
			return err
		}
		if sum, err := sumOf(got); err != nil || sum != f.Sum {
			os.Remove(got)
			return ErrWrong
		}
		if f.Name == "runner.zip" {
			err = unpack(got, filepath.Dir(Runner(m.Dir)))
			os.Remove(got)
		} else {
			err = os.Rename(got, filepath.Join(m.Dir, f.Name))
		}
		if err != nil {
			return errors.New("It is downloaded, but could not be put in its place")
		}
		done += f.Size
	}
	return nil
}

func sumOf(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), err
}

// unpack puts the files of the runner in one folder, which appears only when all are in it. Folders in the archive are left out.
func unpack(archive, to string) error {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer z.Close()
	part := to + ".part"
	os.RemoveAll(part)
	if err := os.MkdirAll(part, 0o755); err != nil {
		return err
	}
	for _, e := range z.File {
		if e.FileInfo().IsDir() {
			continue
		}
		in, err := e.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(filepath.Join(part, filepath.Base(e.Name)))
		if err == nil {
			_, err = io.Copy(out, in)
			if cerr := out.Close(); err == nil {
				err = cerr
			}
		}
		in.Close()
		if err != nil {
			return err
		}
	}
	os.RemoveAll(to)
	return os.Rename(part, to)
}

// Args is what the runner is started with. Four steps are what this model is made for.
func Args(dir, words, to string) []string {
	return []string{"--diffusion-model", filepath.Join(dir, "picture.gguf"), "--vae", filepath.Join(dir, "vae.safetensors"), "--llm", filepath.Join(dir, "words.gguf"),
		"-p", words, "--cfg-scale", "1.0", "--steps", "4", "-W", "1024", "-H", "1024", "--seed", "-1", "--offload-to-cpu", "--vae-tiling", "-o", to}
}

// Name is a file name made of the first words of the request.
func Name(words string) string {
	w := strings.FieldsFunc(words, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	name := []rune(strings.Join(w[:min(len(w), 6)], " "))
	if len(name) == 0 {
		return "Picture"
	}
	return string(name[:min(len(name), 50)])
}
