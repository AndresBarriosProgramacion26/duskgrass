//go:build windows

package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestDownloadSize asks servers of each kind that makers use.
func TestDownloadSize(t *testing.T) {
	const size = 45_000_000
	sent := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/plain", func(w http.ResponseWriter, r *http.Request) { w.Header().Set("Content-Length", fmt.Sprint(size)) })
	mux.HandleFunc("/mirror", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/onlyget", http.StatusFound) })
	mux.HandleFunc("/onlyget", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "HEAD" {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		if r.Header.Get("Range") != "bytes=0-0" {
			t.Error("the whole file is asked for")
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes 0-0/%d", size))
		w.WriteHeader(http.StatusPartialContent)
		n, _ := w.Write([]byte{0})
		sent += n
	})
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "<html>choose a mirror</html>") })
	s := httptest.NewServer(mux)
	defer s.Close()
	for path, want := range map[string]int64{"/plain": size, "/onlyget": size, "/mirror": size, "/page": 0, "/none": 0} {
		if n, from := download(context.Background(), s.URL+path); n != want || from != "127.0.0.1" {
			t.Error(path, n, from)
		}
	}
	if sent > 2 {
		t.Error(sent, "bytes were sent")
	}
}
