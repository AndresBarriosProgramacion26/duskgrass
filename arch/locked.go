package arch

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/binary"
	"hash"
	"hash/crc32"
	"io"
)

/* Zip files with a password: the old way (ZipCrypto) and AES as WinZip and 7-Zip write it. Only for reading. */

func openLocked(x *zip.File, password string) (io.ReadCloser, error) {
	if password == "" {
		return nil, ErrPassword
	}
	raw, err := x.OpenRaw()
	if err != nil {
		return nil, err
	}
	method, size, crc := x.Method, int64(x.CompressedSize64), true
	var r io.Reader
	if method == 99 {
		if r, method, crc, err = aesReader(raw, size, x.Extra, password); err != nil {
			return nil, err
		}
	} else {
		k := newKeys(password)
		head := make([]byte, 12)
		if _, err := io.ReadFull(raw, head); err != nil {
			return nil, err
		}
		k.open(head)
		want := byte(x.CRC32 >> 24)
		if x.Flags&8 != 0 {
			want = byte(x.ModifiedTime >> 8)
		}
		if head[11] != want {
			return nil, ErrWrong
		}
		r = cipherReader{raw, k.open}
	}
	switch method {
	case zip.Store:
	case zip.Deflate:
		r = flate.NewReader(r)
	default:
		return nil, zip.ErrAlgorithm
	}
	if crc {
		r = &checked{r: r, h: crc32.NewIEEE(), want: x.CRC32}
	}
	return io.NopCloser(r), nil
}

type cipherReader struct {
	r    io.Reader
	open func([]byte)
}

func (c cipherReader) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	c.open(b[:n])
	return n, err
}

// checked compares the sum at the end. The first check lets one wrong password in 256 through, so this one says it too.
type checked struct {
	r    io.Reader
	h    hash.Hash32
	want uint32
}

func (c *checked) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	c.h.Write(b[:n])
	if err == io.EOF && c.h.Sum32() != c.want || err != nil && err != io.EOF {
		return n, ErrWrong
	}
	return n, err
}

type keys [3]uint32

func newKeys(password string) *keys {
	k := &keys{0x12345678, 0x23456789, 0x34567890}
	for i := 0; i < len(password); i++ {
		k.next(password[i])
	}
	return k
}

func (k *keys) next(c byte) {
	k[0] = crc32.IEEETable[byte(k[0])^c] ^ k[0]>>8
	k[1] = (k[1]+k[0]&0xff)*134775813 + 1
	k[2] = crc32.IEEETable[byte(k[2])^byte(k[1]>>24)] ^ k[2]>>8
}

func (k *keys) open(b []byte) {
	for i, c := range b {
		t := k[2] | 2
		c ^= byte(t * (t ^ 1) >> 8)
		k.next(c)
		b[i] = c
	}
}

func aesReader(raw io.Reader, size int64, extra []byte, password string) (r io.Reader, method uint16, crc bool, err error) {
	var strength byte
	for len(extra) >= 4 {
		id, n := binary.LittleEndian.Uint16(extra), int(binary.LittleEndian.Uint16(extra[2:]))
		if extra = extra[4:]; n > len(extra) {
			break
		}
		if id == 0x9901 && n >= 7 {
			crc, strength, method = extra[0] == 1, extra[4], binary.LittleEndian.Uint16(extra[5:]) // the second version leaves the sum out
		}
		extra = extra[n:]
	}
	if strength < 1 || strength > 3 {
		return nil, 0, false, zip.ErrFormat
	}
	long := 8 + 8*int(strength)
	head := make([]byte, long/2+2)
	if size -= int64(len(head)) + 10; size < 0 {
		return nil, 0, false, zip.ErrFormat
	}
	if _, err := io.ReadFull(raw, head); err != nil {
		return nil, 0, false, err
	}
	key, err := pbkdf2.Key(sha1.New, password, head[:long/2], 1000, 2*long+2)
	if err != nil {
		return nil, 0, false, err
	}
	if subtle.ConstantTimeCompare(key[2*long:], head[long/2:]) != 1 {
		return nil, 0, false, ErrWrong
	}
	b, err := aes.NewCipher(key[:long])
	if err != nil {
		return nil, 0, false, err
	}
	return &aesData{raw: raw, left: size, b: b, mac: hmac.New(sha1.New, key[long:2*long]), at: 16}, method, crc, nil
}

// aesData is AES in counter mode with the count written the other way round than Go's own does it.
type aesData struct {
	raw   io.Reader
	left  int64
	b     cipher.Block
	mac   hash.Hash
	count uint64
	pad   [16]byte
	at    int
	done  bool
}

func (a *aesData) Read(b []byte) (int, error) {
	if a.left == 0 {
		if !a.done {
			sum := make([]byte, 10)
			if _, err := io.ReadFull(a.raw, sum); err != nil {
				return 0, err
			}
			if a.done = true; !bytes.Equal(sum, a.mac.Sum(nil)[:10]) {
				return 0, zip.ErrChecksum
			}
		}
		return 0, io.EOF
	}
	n, err := a.raw.Read(b[:min(int64(len(b)), a.left)])
	a.mac.Write(b[:n])
	for i := range b[:n] {
		if a.at == 16 {
			a.count++
			var c [16]byte
			binary.LittleEndian.PutUint64(c[:], a.count)
			a.b.Encrypt(a.pad[:], c[:])
			a.at = 0
		}
		b[i] ^= a.pad[a.at]
		a.at++
	}
	if a.left -= int64(n); err == io.EOF && a.left > 0 {
		err = io.ErrUnexpectedEOF
	} else if err == io.EOF {
		err = nil
	}
	return n, err
}
