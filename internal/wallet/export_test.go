package wallet

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"io"
	"strings"
	"testing"
)

func TestExportFormats(t *testing.T) {
	tables := []table{{"transactions", []column{{name: "note"}, num("amount")}, [][]string{
		{"=HYPERLINK(\"http://x\")", "-12.50"},
		{"Bäckerei <&> \x01", ""},
	}}}
	var buf bytes.Buffer
	if err := writeCSV(&buf, tables); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	f, _ := z.Open("transactions.csv")
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil || rows[1][0] != `'=HYPERLINK("http://x")` || rows[1][1] != "-12.50" {
		t.Fatalf("formula text must be neutralized, numbers kept: %q %v", rows, err)
	}
	buf.Reset()
	if err = writeXLSX(&buf, tables); err != nil {
		t.Fatal(err)
	}
	z, err = zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var sheet string
	for _, f := range z.File {
		r, _ := f.Open()
		data, _ := io.ReadAll(r)
		for d := xml.NewDecoder(bytes.NewReader(data)); ; {
			if _, err := d.Token(); err == io.EOF {
				break
			} else if err != nil {
				t.Fatalf("%s is not well-formed XML: %v", f.Name, err)
			}
		}
		if f.Name == "xl/worksheets/sheet1.xml" {
			sheet = string(data)
		}
	}
	if !strings.Contains(sheet, `<c r="B2"><v>-12.50</v></c>`) || strings.Contains(sheet, "<f>") {
		t.Fatalf("amount must be numeric and text never a formula: %s", sheet)
	}
	if cellRef(27, 3) != "AB3" {
		t.Fatal("wrong column letters")
	}
}
