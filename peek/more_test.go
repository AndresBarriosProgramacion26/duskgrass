package peek

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

func zipped(files map[string]string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, text := range files {
		w, _ := z.Create(name)
		w.Write([]byte(text))
	}
	z.Close()
	return b.Bytes()
}

func all(v View) string {
	var s []string
	for _, p := range v.Words {
		s = append(s, p.Text)
	}
	for _, r := range v.Rows {
		s = append(s, strings.Join(r, "|"))
	}
	return strings.Join(s, "\n")
}

func TestMoreKinds(t *testing.T) {
	for name, c := range map[string]struct {
		data       []byte
		kind, want string
	}{
		"a.odt": {zipped(map[string]string{"content.xml": `<o:body xmlns:o="o" xmlns:text="t"><text:h>Title</text:h><text:p>One<text:s/>two <text:span>three</text:span></text:p></o:body>`}), "words", "Title\nOne two three"},
		"a.odp": {zipped(map[string]string{"content.xml": `<b xmlns:draw="d" xmlns:text="t"><draw:page><text:p>First</text:p></draw:page><draw:page><text:p>Second</text:p></draw:page></b>`}), "slides", "First\nSecond"},
		"a.ods": {zipped(map[string]string{"content.xml": `<b xmlns:table="t" xmlns:text="x"><table:table table:name="S"><table:table-row><table:table-cell><text:p>a</text:p></table:table-cell><table:table-cell table:number-columns-repeated="2"><text:p>b</text:p></table:table-cell><table:table-cell table:number-columns-repeated="16000"/></table:table-row><table:table-row table:number-rows-repeated="1000000"><table:table-cell table:number-columns-repeated="16384"/></table:table-row></table:table></b>`}), "table", "a|b|b"},
		"a.epub": {zipped(map[string]string{
			"META-INF/container.xml": `<container><rootfiles><rootfile full-path="O/book.opf"/></rootfiles></container>`,
			"O/book.opf":             `<package><manifest><item id="two" href="2.xhtml"/><item id="one" href="1.xhtml"/></manifest><spine><itemref idref="one"/><itemref idref="two"/></spine></package>`,
			"O/1.xhtml":              `<html><head><style>x{}</style></head><body><h1>Chapter</h1><p>It began&nbsp;here.<br>Then more.</p></body></html>`,
			"O/2.xhtml":              `<html><body><p>The end.</p><script>evil()</script></body></html>`,
		}), "words", "Chapter\nIt began here.\nThen more.\nThe end."},
		"a.rtf": {[]byte(`{\rtf1\ansi{\fonttbl{\f0 Arial;}}{\*\generator x;}\f0 Caf\'e9 \u8364?5\par Second\tab line \{here\}\par}`), "words", "Café €5\nSecond\tline {here}"},
		"a.eml": {[]byte("Subject: =?utf-8?q?Hall=C3=B3?=\r\nFrom: a@example.com\r\nContent-Type: multipart/mixed; boundary=x\r\n\r\n--x\r\nContent-Type: text/plain\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\nSee you=\r\n there.\r\n--x\r\nContent-Type: application/pdf\r\nContent-Disposition: attachment; filename=plan.pdf\r\n\r\n%PDF\r\n--x--\r\n"), "words", "Halló\nFrom: a@example.com\nSee you there.\nAttached: plan.pdf"},
	} {
		v := Look(name, bytes.NewReader(c.data), int64(len(c.data)))
		if v.Kind != c.kind || all(v) != c.want {
			t.Errorf("%s: %s %q %s", name, v.Kind, all(v), v.Note)
		}
		// half a file, and rubbish, must end quietly
		for _, b := range [][]byte{c.data[:len(c.data)/2], []byte("{\\rtf1 {{{\\'\\u"), []byte("PK\x03\x04")} {
			Look(name, bytes.NewReader(b), int64(len(b)))
		}
	}
}
