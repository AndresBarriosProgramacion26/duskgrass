//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"field/study"
)

/* A lesson in the box, run by Duskgrass for the AI on this PC: the model writes the questions, and Duskgrass keeps the
   answers, gives hints in order and notes how each went (study\lesson.go). Nothing of it leaves the PC. */

var boxLesson = &study.Lesson{Path: studyPath, AI: func(ctx context.Context, system, user string, schema json.RawMessage) (string, error) {
	if playing() {
		return "", errGame
	}
	m, err := model(ctx)
	if err != nil {
		return "", err
	}
	return chat(ctx, m, system, user, schema, 4096)
}}

// lesson takes what was typed, if it starts a lesson or answers one.
func (h *hub) lesson(ctx context.Context, q string) (*answer, bool, error) {
	if !h.keeps("study") {
		if study.Starts(q) {
			return nil, true, errStudyOff
		}
		return nil, false, nil
	}
	ctx, stop := context.WithTimeout(ctx, 3*time.Minute) // a question is written and then checked
	defer stop()
	say, going, ours, err := boxLesson.Turn(ctx, q, time.Now())
	if errors.Is(err, context.DeadlineExceeded) {
		err = errors.New("The AI on this PC took too long")
	}
	if !ours || err != nil {
		return nil, ours, err
	}
	return &answer{Action: "lesson", Say: say, Going: going}, true, nil
}

func (h *hub) lessonRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /lesson/stop", func(http.ResponseWriter, *http.Request) { boxLesson.Stop() })
}
