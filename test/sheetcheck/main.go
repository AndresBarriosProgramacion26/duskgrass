// Checks "Ask a spreadsheet" in the built program with made-up files, over the same addresses its page uses.
// go run ./test/sheetcheck Duskgrass.exe [-ask]
//
// It starts a test copy with no window (--apart), so it takes no screen and no input. DuckDB has to be on the PC
// (winget install DuckDB.cli). -ask also asks one question, which needs the AI on this PC. Ends with one line:
// SHEET PASSED: True or False.
package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

var (
	base, key string
	failed    bool
)

func check(what string, ok bool, got any) {
	if ok {
		fmt.Println("ok    ", what)
		return
	}
	failed = true
	fmt.Println("WRONG ", what, got)
}

func call(method, path string, body []byte) (int, string) {
	r, _ := http.NewRequest(method, base+path, bytes.NewReader(body))
	r.Header.Set("Cookie", "k="+key)
	r.Header.Set("X-Field", "1")
	res, err := (&http.Client{Timeout: 4 * time.Minute}).Do(r)
	if err != nil {
		return 0, err.Error()
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, strings.TrimSpace(string(b))
}

func post(path string, v any) (int, string) {
	b, _ := json.Marshal(v)
	return call("POST", path, b)
}

type view struct {
	Engine bool
	Name   string
	Rows   int
	Cols   []string
	Notes  []string
}

func seen(code int, text string) (v view) {
	if code == 200 {
		json.Unmarshal([]byte(text), &v)
	}
	return v
}

func workbook() []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	rows := `<row r="1"><c r="A1" t="str"><v>When</v></c><c r="B1" t="str"><v>Amount</v></c></row>`
	for i := 2; i <= 401; i++ {
		rows += fmt.Sprintf(`<row r="%d"><c r="A%d" s="1"><v>46115</v></c><c r="B%d"><v>12.5</v></c></row>`, i, i, i)
	}
	for name, body := range map[string]string{
		"xl/workbook.xml":            `<workbook xmlns:r="r"><sheets><sheet name="April" r:id="a"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="a" Target="worksheets/s.xml"/></Relationships>`,
		"xl/styles.xml":              `<styleSheet><cellXfs><xf numFmtId="0"/><xf numFmtId="14"/></cellXfs></styleSheet>`,
		"xl/worksheets/s.xml":        `<worksheet><sheetData>` + rows + `</sheetData></worksheet>`,
	} {
		w, _ := z.Create(name)
		w.Write([]byte(body))
	}
	z.Close()
	return b.Bytes()
}

const orders = "Made-up orders\n\nItem,Amount (Rs),Status,Date\nPen,\"1,200\",Paid,03/04/2026\n\"Ink, blue\",300,Refunded,25/04/2026\nPad,500,Paid,26/04/2026\n"

func main() {
	if len(os.Args) < 2 {
		fmt.Println("go run ./test/sheetcheck Duskgrass.exe [-ask]")
		os.Exit(2)
	}
	exe, _ := filepath.Abs(os.Args[1])
	work, err := os.MkdirTemp("", "sheetcheck")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(work)
	at := filepath.Join(work, "address")
	c := exec.Command(exe, "--apart", "--serve="+at)
	c.Stderr = os.Stderr
	if err := c.Start(); err != nil {
		fmt.Println("It did not start:", err, "\nSHEET PASSED: False")
		os.Exit(1)
	}
	for i := 0; i < 200; i++ {
		if b, err := os.ReadFile(at); err == nil {
			if u, err := url.Parse(strings.TrimSpace(string(b))); err == nil && u.Host != "" {
				base, key = "http://"+u.Host, u.Query().Get("k")
				break
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	func() {
		if base == "" {
			check("it gives its address", false, "")
			return
		}
		// a test copy stops by itself after a minute with no page, so this stands in for one
		listen, _ := http.NewRequest("GET", base+"/events", nil)
		listen.Header.Set("Cookie", "k="+key)
		events, err := http.DefaultClient.Do(listen)
		if err != nil {
			check("it listens", false, err)
			return
		}
		go io.Copy(io.Discard, events.Body)
		post("/hide", map[string]any{"hide": false})
		code, text := call("GET", "/sheet", nil)
		if !seen(code, text).Engine {
			check("DuckDB is found", false, text)
			return
		}
		check("DuckDB is found", true, "")

		code, text = call("POST", "/sheet/drop?name=orders.csv", []byte(orders))
		v := seen(code, text)
		check("a dropped CSV is read, its title line left out", v.Rows == 3 && slices.Equal(v.Cols, []string{"Item", "Amount (Rs)", "Status", "Date"}) && slices.Contains(v.Notes, "Read as numbers: Amount (Rs)"), text)

		file := filepath.Join(work, "made-up.xlsx")
		os.WriteFile(file, workbook(), 0o600)
		code, text = post("/sheet/file", map[string]string{"dir": work, "name": "made-up.xlsx"})
		v = seen(code, text)
		check("an Excel file from the Files page is read whole", v.Rows == 400 && slices.Equal(v.Cols, []string{"When", "Amount"}), text)

		code, text = call("POST", "/sheet/drop?name=notes.txt", []byte("hello"))
		check("another kind of file is refused in words", code == 422 && strings.Contains(text, "CSV"), text)

		code, text = call("POST", "/sheet/drop?name=orders.csv", []byte(orders))
		if slices.Contains(os.Args[2:], "-ask") {
			began := time.Now()
			code, text = post("/sheet/ask", map[string]string{"q": "what is the total amount of paid orders?"})
			var a struct{ Rows [][]string }
			json.Unmarshal([]byte(text), &a)
			check("a question is answered", code == 200 && len(a.Rows) == 1 && strings.HasPrefix(a.Rows[0][len(a.Rows[0])-1], "1700"), text)
			fmt.Println("       in", time.Since(began).Round(time.Second), text)
		} else {
			fmt.Println("       asking was not tried (run with -ask where there is an AI on this PC)")
		}

		kept := filepath.Join(filepath.Dir(exe), "data", "sheet")
		_, err = os.Stat(filepath.Join(kept, "data.duckdb"))
		check("the loaded copy is kept while the file is open", err == nil, err)
		post("/sheet/close", struct{}{})
		_, err = os.Stat(kept)
		check("closing the file removes the copy", os.IsNotExist(err), err)
		call("POST", "/sheet/drop?name=orders.csv", []byte(orders))
		post("/hide", map[string]any{"hide": true})
		time.Sleep(time.Second)
		_, err = os.Stat(kept)
		check("hiding details removes it too", os.IsNotExist(err), err)
		post("/hide", map[string]any{"hide": false})
	}()
	c.Process.Kill()
	c.Wait()
	if failed {
		fmt.Println("SHEET PASSED: False")
		os.RemoveAll(work)
		os.Exit(1)
	}
	fmt.Println("SHEET PASSED: True")
}
