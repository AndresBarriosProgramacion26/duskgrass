package within

import (
	"errors"
	"io"
	"strings"
	"time"

	"github.com/ledongthuc/pdf"
)

/*
A PDF holds letters and where they stand, not words. Spaces are put where there is a gap; a program that made the file
may still have cut a word in pieces, so a search in a PDF does not look at spaces.
*/

const (
	mostPages = 2000
	longest   = 10 * time.Second // for one PDF
)

var errLong = errors.New("it takes too long")

type page struct {
	out  strings.Builder
	end  time.Time
	line float64 // the height of the last line begun with Tm
}

func printed(f io.ReaderAt, size int64) (string, error) {
	r, err := pdf.NewReader(f, size)
	if err != nil {
		return "", err
	}
	p := &page{end: time.Now().Add(longest)}
	for i := 1; i <= min(r.NumPage(), mostPages) && p.out.Len() <= mostWords && time.Now().Before(p.end); i++ {
		if g := r.Page(i); !g.V.IsNull() {
			p.safely(g.V.Key("Contents"), g.Resources())
			p.out.WriteByte('\n')
		}
	}
	return p.out.String(), nil
}

// safely reads one page. When that goes wrong, what was read of it stays and the next page is tried.
func (p *page) safely(what, with pdf.Value) {
	defer func() { recover() }()
	p.read(what, with, 0)
}

func (p *page) read(what, with pdf.Value, depth int) {
	if k := what.Kind(); k != pdf.Stream && k != pdf.Array {
		return
	}
	fonts := map[string]*pdf.Font{}
	var font *pdf.Font
	show := func(v pdf.Value) {
		s := v.RawString()
		if font != nil {
			s = font.Encoder().Decode(s)
		}
		p.out.WriteString(s)
	}
	pdf.Interpret(what, func(stack *pdf.Stack, op string) {
		if p.out.Len() > mostWords || time.Now().After(p.end) {
			panic(errLong)
		}
		args := make([]pdf.Value, stack.Len())
		for i := len(args) - 1; i >= 0; i-- {
			args[i] = stack.Pop()
		}
		n := len(args)
		switch {
		case op == "Tf" && n == 2:
			name := args[0].Name()
			if fonts[name] == nil {
				fonts[name] = &pdf.Font{V: with.Key("Font").Key(name)}
			}
			font = fonts[name]
		case op == "BT":
			p.out.WriteByte(' ')
		case (op == "Td" || op == "TD") && n == 2:
			if args[1].Float64() != 0 {
				p.out.WriteByte('\n')
			} else {
				p.out.WriteByte(' ')
			}
		case op == "Tm" && n == 6:
			if y := args[5].Float64(); y != p.line {
				p.out.WriteByte('\n')
				p.line = y
			}
		case op == "T*":
			p.out.WriteByte('\n')
		case (op == "Tj" || op == "'" || op == `"`) && n > 0:
			if op != "Tj" {
				p.out.WriteByte('\n')
			}
			show(args[n-1])
		case op == "TJ" && n == 1:
			for i := range args[0].Len() {
				if v := args[0].Index(i); v.Kind() == pdf.String {
					show(v)
				} else if v.Float64() < -180 { // thousandths of the letter size, so about the width of a space
					p.out.WriteByte(' ')
				}
			}
		case op == "Do" && n == 1 && depth < 4: // a piece that is drawn on several pages, or the whole page in one
			x := with.Key("XObject").Key(args[0].Name())
			if x.Key("Subtype").Name() != "Form" {
				return
			}
			own := x.Key("Resources")
			if own.IsNull() {
				own = with
			}
			p.read(x, own, depth+1)
		}
	})
}
