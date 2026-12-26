package local

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDrawHearsItPieceByPiece(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for i, p := range []string{`{"a":[`, `{}`, `,`, `{}]}`} {
			fmt.Fprintf(w, "{\"message\":{\"content\":%q},\"done\":%v}\n", p, i == 3)
		}
	}))
	defer s.Close()
	a := &AI{Model: "m", base: s.URL, web: here()}
	var heard []string
	said, err := a.Draw(context.Background(), "s", "u", json.RawMessage(`{}`), 100, 50, func(x string) { heard = append(heard, x) })
	if err != nil || said != `{"a":[{},{}]}` || len(heard) != 2 || heard[1] != said {
		t.Fatal(said, heard, err)
	}
}
