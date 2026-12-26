package convert

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

/* Locking PDFs with a password (AES, 256 bit) and taking it off again, each as a new file. */

var errNoSecret = errors.New("Type the password in the box on the Files page")

func (m *maker) lock(op Op, files []string) (r Result, err error) {
	if op.Secret == "" {
		return r, errNoSecret
	}
	for i, f := range files {
		m.at = int64(i)
		m.step(0)
		c := config()
		c.UserPW, c.OwnerPW = op.Secret, op.Secret
		out, name := m.temp(".pdf"), stem(f)
		if op.Do == "lock" {
			c.EncryptUsingAES, c.EncryptKeyLength, c.Permissions = true, 256, model.PermissionsAll
			err, name = api.EncryptFile(m.ctx, f, out, c), name+" locked"
		} else {
			err, name = api.DecryptFile(m.ctx, f, out, c), strings.TrimSuffix(name, " locked")+" unlocked"
		}
		if err != nil {
			if m.ctx.Err() != nil {
				return r, m.ctx.Err()
			}
			// the engine's own words are not passed on, so that nothing typed can show up in them
			said, base := strings.ToLower(err.Error()), filepath.Base(f)
			switch {
			case op.Do == "unlock" && strings.Contains(said, "not encrypted"):
				return r, errors.New(base + " has no password")
			case op.Do == "unlock" && strings.Contains(said, "password"):
				return r, errors.New("That password does not open " + base)
			case op.Do == "lock" && (strings.Contains(said, "encrypted") || strings.Contains(said, "password")):
				return r, errors.New(base + " has a password already")
			}
			return r, errors.New(base + " could not be read. It may be damaged")
		}
		made, err := m.keep(out, name, ".pdf")
		if err != nil {
			return r, err
		}
		r.Made = append(r.Made, made)
	}
	switch {
	case len(r.Made) > 1:
		r.Note = fmt.Sprintf("%d new PDFs are ready", len(r.Made))
	case op.Do == "lock":
		r.Note = filepath.Base(r.Made[0]) + " asks for the password. The one without it is still there too"
	default:
		r.Note = filepath.Base(r.Made[0]) + " opens without a password"
	}
	return r, nil
}
