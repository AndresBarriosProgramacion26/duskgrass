package peek

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func look(name string, b []byte) View { return Look(name, bytes.NewReader(b), int64(len(b))) }

func office(parts map[string]string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for n, s := range parts {
		w, _ := z.Create(n)
		w.Write([]byte(s))
	}
	z.Close()
	return b.Bytes()
}

func TestText(t *testing.T) {
	for name, c := range map[string]struct {
		in   []byte
		want string
	}{
		"plain.txt": {[]byte("one\r\ntwo"), "one\r\ntwo"}, "bom.txt": {[]byte("\xef\xbb\xbfග"), "ග"}, "wide.txt": {[]byte("\xff\xfeh\x00i\x00"), "hi"},
		"old.txt": {[]byte("caf\xe9 costs \x80 5 and a bit more"), "café costs € 5 and a bit more"}, "noending": {[]byte("#!/bin/sh"), "#!/bin/sh"},
	} {
		if v := look(name, c.in); v.Kind != "text" || v.Text != c.want {
			t.Errorf("%s: %+v", name, v)
		}
	}
	if v := look("x.bin", []byte("MZ\x00\x01\x02")); v.Kind != "none" || v.Text != "" {
		t.Error("a program shown as text", v)
	}
	if v := look("a.txt", nil); v.Note == "" {
		t.Error("an empty file says nothing")
	}
	long := strings.Repeat("ග", mostText) // three bytes each, so the cut falls inside one
	if v := look("long.md", []byte(long)); !v.Cut || !v.Mark || !strings.HasPrefix(long, v.Text) || len(v.Text) < mostText-4 {
		t.Error("cut inside a letter", len(v.Text), v.Kind)
	}
}

func TestTable(t *testing.T) {
	v := look("a.csv", []byte("name;price\n\"a;b\";2\n"))
	if v.Kind != "table" || len(v.Rows) != 2 || v.Rows[1][0] != "a;b" {
		t.Errorf("%+v", v)
	}
	if v = look("b.csv", []byte(strings.Repeat("1,2\n", 999))); len(v.Rows) != mostRows || !v.Cut {
		t.Error("too many rows", len(v.Rows), v.Cut)
	}
}

const rel = `<Relationships><Relationship Id="r1" Target="%"/></Relationships>`

func TestOffice(t *testing.T) {
	v := look("a.docx", office(map[string]string{"word/document.xml": `<w:document xmlns:w="w"><w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>Glass</w:t></w:r></w:p><w:p><w:r><w:t>One </w:t><w:tab/><w:t>two</w:t></w:r><w:r><w:instrText>PAGE</w:instrText></w:r></w:p></w:document>`}))
	if v.Kind != "words" || len(v.Words) != 2 || !v.Words[0].Head || v.Words[1].Text != "One \ttwo" {
		t.Errorf("%+v", v)
	}
	book := map[string]string{"xl/workbook.xml": `<workbook xmlns:r="r"><sheets><sheet name="Hidden" state="hidden" r:id="r0"/><sheet name="Prices" r:id="r1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": strings.Replace(rel, "%", "worksheets/sheet2.xml", 1),
		"xl/styles.xml":              `<styleSheet><numFmts><numFmt numFmtId="170" formatCode="#,##0 &quot;days&quot;"/><numFmt numFmtId="171" formatCode="dd/mm"/></numFmts><cellStyleXfs><xf numFmtId="14"/></cellStyleXfs><cellXfs><xf numFmtId="0"/><xf numFmtId="14"/><xf numFmtId="170"/><xf numFmtId="171"/></cellXfs></styleSheet>`,
		"xl/sharedStrings.xml":       `<sst><si><t>no</t></si><si><r><t>Gift </t></r><r><t>box</t></r></si></sst>`,
		"xl/worksheets/sheet2.xml":   `<worksheet><sheetData><row r="2"><c r="A2" t="s"><v>1</v></c><c r="C2" s="1"><v>46379</v></c><c r="D2" s="2"><v>46379</v></c><c r="E2" s="3"><v>46379.5</v></c></row><row r="3"><c r="B3"><v>0.30000000000000004</v></c><c r="C3" t="b"><v>1</v></c><c r="D3" t="inlineStr"><is><t>in</t></is></c></row></sheetData></worksheet>`}
	v = look("a.xlsx", office(book))
	got, _ := json.Marshal(v.Rows)
	if want := `[[],["Gift box","","23 Dec 2026","46379","23 Dec 2026, 12:00 PM"],["","0.3","Yes","in"]]`; string(got) != want || v.Sheet != "Prices" {
		t.Errorf("%s\n%s\n%+v", got, want, v)
	}
	if v = look("a.pptx", office(map[string]string{"ppt/presentation.xml": `<p:presentation xmlns:r="r"><p:sldId id="256" r:id="r1"/></p:presentation>`, "ppt/_rels/presentation.xml.rels": strings.Replace(rel, "%", "slides/slide7.xml", 1), "ppt/slides/slide7.xml": `<a><p><r><t>Week 11</t></r></p><p><t>Point</t></p></a>`})); len(v.Words) != 2 || v.Words[0].Slide != 1 {
		t.Errorf("%+v", v)
	}
	for _, name := range []string{"a.docx", "a.xlsx", "a.pptx"} {
		if v = look(name, []byte("not a zip")); v.Kind != "none" || v.Note == "" {
			t.Error(name, v)
		}
	}
}

// What is served as it is decides what the web view does with it, so nothing that can carry a page may be in the list.
func TestRaw(t *testing.T) {
	for e, typ := range Types {
		if !strings.HasPrefix(typ, "image/") && !strings.HasPrefix(typ, "video/") && !strings.HasPrefix(typ, "audio/") && typ != "application/pdf" {
			t.Error(e, typ)
		}
	}
	if Raw("a.html") != "" || Raw("A.PNG") == "" || !Archive("x.TAR.GZ") || Archive("zip") {
		t.Error("wrong")
	}
}

func TestReal(t *testing.T) { // PEEK=<folder> go test -v -run Real ./peek
	d := os.Getenv("PEEK")
	l, _ := os.ReadDir(d)
	for _, e := range l {
		f, err := os.Open(d + "/" + e.Name())
		if err != nil {
			t.Fatal(err)
		}
		i, _ := f.Stat()
		b, _ := json.Marshal(Look(e.Name(), f, i.Size()))
		t.Log(e.Name(), len(b), string(b[:min(len(b), 700)]))
		f.Close()
	}
}

func FuzzLook(f *testing.F) {
	f.Add("a.xlsx", office(map[string]string{"xl/workbook.xml": "<a/>"}))
	f.Fuzz(func(t *testing.T, name string, b []byte) { look(name, b) })
}
