package beam

import (
	"bytes"
	"crypto/rand"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"

	"golang.org/x/crypto/nacl/secretbox"
)

/* What goes over the network is locked with a key that is only in the address on the PC's screen, after its #, which a
   browser never sends. So someone who listens on the network gets nothing they can read. It does not stop someone who can
   change what passes: they could change the page that opens it. */

// MostSealed is the largest file that is locked: the phone opens it in its memory.
const MostSealed = 500 << 20

const piece = 256 << 10

//go:embed page/index.html
var page []byte

//go:embed page/open.js
var opener []byte

//go:embed page/nacl.js
var nacl []byte // TweetNaCl.js 1.0.3, public domain (page/nacl-LICENSE.txt)

// seal writes r locked: 16 bytes that start the numbers of this one answer, then pieces, each its length and its box. The
// first piece says the name and size. The last is marked, so that a file cut short is not taken for a whole one.
func seal(w io.Writer, key *[32]byte, name string, size int64, r io.Reader) error {
	var nonce [24]byte
	rand.Read(nonce[:16])
	if _, err := w.Write(nonce[:16]); err != nil {
		return err
	}
	count := uint32(0)
	put := func(b []byte, last bool) error {
		binary.BigEndian.PutUint32(nonce[16:], count)
		count++
		if last {
			nonce[23] = 1
		}
		box := secretbox.Seal(make([]byte, 4), b, &nonce, key)
		binary.BigEndian.PutUint32(box, uint32(len(box)-4))
		_, err := w.Write(box)
		return err
	}
	head, _ := json.Marshal(map[string]any{"name": name, "size": size})
	if err := put(head, size == 0); err != nil {
		return err
	}
	buf := make([]byte, piece)
	for left := size; left > 0; {
		n := int(min(left, piece))
		if _, err := io.ReadFull(r, buf[:n]); err != nil {
			return err
		}
		left -= int64(n)
		if err := put(buf[:n], left == 0); err != nil {
			return err
		}
	}
	return nil
}

// sealed serves the page that opens the file, what it runs on, and the file locked. It says whether the whole file went.
func sealed(w http.ResponseWriter, r *http.Request, token string, key *[32]byte, name string, size int64, file io.ReaderAt) (all bool) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'unsafe-inline'; connect-src 'self'")
	switch r.URL.Path {
	case token:
		h.Set("Content-Type", "text/html; charset=utf-8")
		w.Write(bytes.ReplaceAll(page, []byte("TOKEN"), []byte(token)))
	case token + "/nacl.js", token + "/open.js":
		h.Set("Content-Type", "text/javascript")
		if r.URL.Path == token+"/nacl.js" {
			w.Write(nacl)
		} else {
			w.Write(opener)
		}
	case token + "/data":
		h.Set("Content-Type", "application/octet-stream")
		return r.Method == http.MethodGet && seal(w, key, name, size, io.NewSectionReader(file, 0, size)) == nil
	default:
		http.NotFound(w, r)
	}
	return false
}
