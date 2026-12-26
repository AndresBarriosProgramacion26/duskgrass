//go:build windows

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"field/arch"
	"field/draw"
	"field/fetch"
	"field/local"
	"field/yes"

	"golang.org/x/sys/windows"
)

/* "Make a picture": see package draw. The model and its runner are downloaded once, after a yes, into Duskgrass's own
   data folder, so removing Duskgrass removes them. A picture is one process that ends, and none runs beside a game. */

var drawing sync.Mutex // one picture at a time: the card holds one

var drawingFiles = sync.OnceValue(func() *fetch.Manager {
	return &fetch.Manager{Dir: data(filepath.Join("models", "picture")), State: data("models" + apart + ".json"), Room: freeRoom}
})

var getDrawing = action{id: "draw-get", level: asks, plan: func(*hub, string) (q yes.Question, run func() error, err error) {
	m := drawingFiles()
	_, size := draw.Missing(m.Dir, draw.Files)
	q = yes.Question{Title: "Download the picture model?", Yes: "Download it", Lines: []string{
		"From huggingface.co and github.com",
		sizeWords(size) + ". That is a large download, so check that you are on the right network",
		"FLUX.2 klein and stable-diffusion.cpp, both free to use. It runs only when you ask for a picture",
	}}
	return q, func() error {
		jobs.startAs("download.model", 0, "Downloading the picture model", "", onlyWords(func(ctx context.Context, progress func(int64, int64)) (string, error) {
			defer debug.FreeOSMemory()
			if err := draw.Get(ctx, m, draw.Files, progress); err != nil {
				return "", err
			}
			return "Ready. Ask for your picture again", nil
		}))
		return nil
	}, nil
}}

// drawPicture makes a picture from the words into Pictures, Duskgrass. Without the model it asks to download it.
func (h *hub) drawPicture(words string) error {
	if words = strings.TrimSpace(words); words == "" || len(words) > 1000 {
		return errors.New("Say what the picture should show")
	}
	m := drawingFiles()
	if l, _ := draw.Missing(m.Dir, draw.Files); len(l) > 0 {
		return h.question("", getDrawing, "", false)
	}
	if playing() {
		return errors.New("Pictures wait while a game has the screen")
	}
	if localJob() { // both want the graphics card
		return errors.New("Pictures wait while the AI on this PC has a job")
	}
	pictures, err := windows.KnownFolderPath(windows.FOLDERID_Pictures, 0)
	if err != nil {
		return errors.New("Windows did not say where Pictures is")
	}
	dir := filepath.Join(pictures, "Duskgrass")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return errors.New("The folder for pictures could not be made")
	}
	if !drawing.TryLock() {
		return errors.New("A picture is already being made")
	}
	jobs.startAs("picture", 0, "Making a picture", dir, func(ctx context.Context, _ func(int64, int64)) (outcome, error) {
		defer drawing.Unlock()
		ctx, stop := context.WithTimeout(ctx, 10*time.Minute)
		defer stop()
		local.Rest(ctx) // the model that chose this action gives up the card first
		ctx, game := context.WithCancelCause(ctx)
		defer game(nil)
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case <-time.After(2 * time.Second):
					if playing() {
						game(errors.New("Stopped, because a game has the screen"))
					}
				}
			}
		}()
		to := arch.Free(dir, draw.Name(words), ".png")
		c := exec.CommandContext(ctx, draw.Runner(m.Dir), draw.Args(m.Dir, words, to)...)
		c.SysProcAttr = &windows.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW | windows.BELOW_NORMAL_PRIORITY_CLASS}
		err := c.Run()
		if cause := context.Cause(ctx); cause != nil || err != nil || !exists(to) {
			os.Remove(to)
			if cause != nil {
				return outcome{}, cause
			}
			return outcome{}, errors.New("The picture could not be made")
		}
		if err := draw.Mark(to); err != nil {
			os.Remove(to)
			return outcome{}, errors.New("The picture could not be marked as made by an AI, so it was not kept")
		}
		return outcome{filepath.Base(to) + " is in Pictures, in Duskgrass", []string{to}, made("make", to)}, nil
	})
	return nil
}
