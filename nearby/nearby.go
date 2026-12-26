// Package nearby exchanges files and text with phones and PCs on the same network, speaking the protocol of LocalSend
// (https://github.com/localsend/protocol, version 2), so that the other side needs only that free app: it is on Android,
// iPhone, Windows, macOS and Linux. Only its encrypted form is spoken. Nothing listens and nothing is announced except
// while a search or a receive the person started is running.
package nearby

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"io/fs"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

const (
	Port    = 53317
	version = "2.1"
)

var group = net.IPv4(224, 0, 0, 167)

// Device is a phone or PC that answered. ID is the fingerprint of the certificate it proved it holds, never what it claims.
type Device struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
	Addr string `json:"-"`
	Port int    `json:"-"`
}

// info is what each side says of itself.
type info struct {
	Alias       string `json:"alias"`
	Version     string `json:"version"`
	DeviceModel string `json:"deviceModel,omitempty"`
	DeviceType  string `json:"deviceType,omitempty"`
	Fingerprint string `json:"fingerprint"`
	Port        int    `json:"port,omitempty"`
	Protocol    string `json:"protocol,omitempty"`
	Download    bool   `json:"download"`
	Announce    *bool  `json:"announce,omitempty"`
}

type file struct {
	ID       string `json:"id"`
	FileName string `json:"fileName"`
	Size     int64  `json:"size"`
	FileType string `json:"fileType"`
	Preview  string `json:"preview,omitempty"`
}

type offer struct {
	Info  info            `json:"info"`
	Files map[string]file `json:"files"`
}

type taken struct {
	SessionID string            `json:"sessionId"`
	Files     map[string]string `json:"files"`
}

// Self is this PC as the others see it.
type Self struct {
	Name string
	ID   string
	cert tls.Certificate
}

func (s Self) info(port int) info {
	return info{Alias: s.Name, Version: version, DeviceModel: "Windows", DeviceType: "desktop", Fingerprint: s.ID, Port: port, Protocol: "https"}
}

func fingerprint(der []byte) string {
	h := sha256.Sum256(der)
	return strings.ToUpper(hex.EncodeToString(h[:]))
}

// Load gives this PC the identity kept in path, making one the first time.
func Load(path, name string) (Self, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		if b, err = newIdentity(); err != nil {
			return Self{}, err
		}
		if err = os.MkdirAll(filepath.Dir(path), 0o700); err == nil {
			err = os.WriteFile(path, b, 0o600)
		}
	}
	if err != nil {
		return Self{}, errors.New("This PC's sharing identity can't be read or written")
	}
	c, err := tls.X509KeyPair(b, b)
	if err != nil {
		return Self{}, errors.New("This PC's sharing identity is damaged. Remove " + filepath.Base(path) + " to make a new one")
	}
	return Self{Name: name, ID: fingerprint(c.Certificate[0]), cert: c}, nil
}

func newIdentity() ([]byte, error) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	t := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: "LocalSend User"},
		NotBefore: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), NotAfter: time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth}}
	der, err := x509.CreateCertificate(rand.Reader, t, t, &k.PublicKey, k)
	if err != nil {
		return nil, err
	}
	key, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		return nil, err
	}
	return append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key})...), nil
}

// plain makes a name another device chose safe to show: one line, no hidden or direction-changing letters, not long.
func plain(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, s)
	if r := []rune(strings.TrimSpace(s)); len(r) > 60 {
		return string(r[:60]) + "…"
	} else {
		return string(r)
	}
}

func device(i info, id, addr string, port int) Device {
	d := Device{ID: id, Name: plain(i.Alias), Kind: "computer", Addr: addr, Port: port}
	if i.DeviceType == "mobile" {
		d.Kind = "phone"
	}
	if d.Name == "" {
		d.Name = "A device without a name"
	}
	return d
}
