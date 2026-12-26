//go:build windows

package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"field/agenda"
	"field/part"
)

/* The person's calendars, read from the address each service publishes them at (package agenda has the rules). Only the
   person adds one, on its page: there is no action for it, so no AI can add, remove or read an address. What is on them
   goes with what waits for the person, which an outside AI gets only after they say yes. */

var calendarStore = sync.OnceValue(func() *agenda.Store {
	client := &http.Client{Timeout: 30 * time.Second}
	// a test serves made-up calendars itself, with a certificate of its own
	if f := os.Getenv("FIELD_CALENDAR_CERT"); apart != "" && f != "" {
		if b, err := os.ReadFile(f); err == nil {
			pool := x509.NewCertPool()
			pool.AppendCertsFromPEM(b)
			client.Transport = &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}
		}
	}
	return &agenda.Store{Path: filepath.Join(mine(), "calendars.json"), Seal: seal, Unseal: unseal,
		Get: func(ctx context.Context, address string) ([]byte, error) { return agenda.Fetch(ctx, client, address) }}
})

const calendarsEvery = 15 * time.Minute

var _ = plugIn(piece{
	Part: part.Part{ID: "calendars", Name: "Your calendars", About: "Reads your Google, Outlook or iCloud calendar, and never writes to it", Slot: part.Feature,
		Touches: &part.Touches{Net: []string{"internet"}}},
	start: func() {
		for ; ; time.Sleep(time.Minute) {
			if partOn("calendars") {
				calendarStore().Refresh(context.Background(), time.Now(), calendarsEvery)
			}
		}
	},
	turned: func(on bool) {
		calendarStore().Forget()
		if on {
			go calendarStore().Refresh(context.Background(), time.Now(), 0)
		}
	},
	routes: func(_ *hub, handle func(string, http.HandlerFunc), hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
		// change asks for what a button on the page sends, and gives back the list as it then is
		change := func(path string, f func(context.Context, map[string]string) error) {
			handle("POST "+path, func(w http.ResponseWriter, r *http.Request) {
				if hidden(w) {
					return
				}
				var in map[string]string
				err := errOff
				if partOn("calendars") {
					if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&in) != nil {
						err = errors.New("That could not be read")
					} else {
						err = f(r.Context(), in)
					}
				}
				var l []agenda.Info
				if err == nil {
					l, err = calendarStore().List(time.Now())
				}
				give(w, l, err)
			})
		}
		handle("GET /calendars", func(w http.ResponseWriter, r *http.Request) {
			if hidden(w) {
				return
			}
			if !partOn("calendars") {
				give(w, nil, errOff)
				return
			}
			l, err := calendarStore().List(time.Now())
			give(w, l, err)
		})
		change("/calendars/add", func(ctx context.Context, in map[string]string) error {
			return calendarStore().Add(ctx, in["address"], in["name"], in["area"], time.Now())
		})
		change("/calendars/remove", func(_ context.Context, in map[string]string) error { return calendarStore().Remove(in["id"]) })
		change("/calendars/read", func(ctx context.Context, _ map[string]string) error {
			calendarStore().Refresh(ctx, time.Now(), 0)
			return nil
		})
	},
})

// withCalendars is the day with what is on the person's calendars put in, while the part is on.
func withCalendars(day json.RawMessage) json.RawMessage {
	if !partOn("calendars") {
		return day
	}
	return calendarStore().Day(day, time.Now())
}

// seal locks bytes to this person on this PC (Windows' data protection).
func seal(b []byte) ([]byte, error) { return dpapi(b, windows.CryptProtectData) }

func unseal(b []byte) ([]byte, error) {
	return dpapi(b, func(in *windows.DataBlob, _ *uint16, entropy *windows.DataBlob, reserved uintptr, prompt *windows.CryptProtectPromptStruct, flags uint32, out *windows.DataBlob) error {
		return windows.CryptUnprotectData(in, nil, entropy, reserved, prompt, flags, out)
	})
}

func dpapi(b []byte, f func(*windows.DataBlob, *uint16, *windows.DataBlob, uintptr, *windows.CryptProtectPromptStruct, uint32, *windows.DataBlob) error) ([]byte, error) {
	if len(b) == 0 {
		return nil, errors.New("Nothing to lock")
	}
	in := windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
	var out windows.DataBlob
	if err := f(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}
