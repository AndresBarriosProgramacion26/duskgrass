// Package guests opens software that isn't Windows' own: apps on the owner's Android phone, and Linux apps.
//
// Nothing here runs until it is asked for, and nothing is installed. A name is only ever matched against a list read
// from the system it belongs to, and what is started is an argument list, never a command line.
package guests

import (
	"context"
	"errors"
	"slices"
	"strings"
)

// App is one program a guest system has.
type App struct {
	Name string `json:"name"`
	ID   string `json:"id"`
}

// Source is one guest system.
type Source interface {
	Apps(ctx context.Context) ([]App, error)
	Open(ctx context.Context, a App) error
}

var (
	ErrNone = errors.New("No app has that name")
	ErrMany = errors.New("More than one app has that in its name")
)

// Find picks the app meant by name: its whole name, or a part of it that only one has.
func Find(l []App, name string) (App, error) {
	want := strings.ToLower(strings.TrimSpace(name))
	if want == "" {
		return App{}, ErrNone
	}
	if i := slices.IndexFunc(l, func(a App) bool { return strings.ToLower(a.Name) == want }); i >= 0 {
		return l[i], nil
	}
	var found []App
	for _, a := range l {
		if strings.Contains(strings.ToLower(a.Name), want) {
			found = append(found, a)
		}
	}
	switch len(found) {
	case 0:
		return App{}, ErrNone
	case 1:
		return found[0], nil
	}
	return App{}, ErrMany
}

// Open finds the app by name in a source and opens it.
func Open(ctx context.Context, s Source, name string) error {
	l, err := s.Apps(ctx)
	if err != nil {
		return err
	}
	a, err := Find(l, name)
	if err != nil {
		return err
	}
	return s.Open(ctx, a)
}
