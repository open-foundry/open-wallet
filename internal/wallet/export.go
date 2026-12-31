package wallet

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type column struct {
	name   string
	number bool
}
type table struct {
	name    string
	columns []column
	rows    [][]string
}

func text(names ...string) []column {
	out := make([]column, len(names))
	for i, n := range names {
		out[i] = column{name: n}
	}
	return out
}
func num(name string) column { return column{name, true} }

const utc = `'YYYY-MM-DD"T"HH24:MI:SS"Z"'`

// Credentials, grants and global reference rates are deliberately not exported.
var exports = []struct {
	name    string
	columns []column
	sql     string
}{
	{"accounts", append(text("id", "name", "kind", "currency", "opened"), num("opening")),
		`select id::text,name,kind,currency,opened::text,opening::text from accounts where space=$1 order by name`},
	{"ownership", append(text("account", "effective", "username"), num("percent")),
		`select a.name,s.effective::text,u.username,s.percent::text from splits s join accounts a on a.id=s.account join users u on u.id=s.person where a.space=$1 order by a.name,s.effective,u.username`},
	{"transactions", []column{{name: "id"}, {name: "date"}, {name: "account_id"}, {name: "account"}, {name: "kind"}, num("amount"), {name: "currency"}, num("euro"), {name: "category"}, {name: "note"}, {name: "symbol"}, num("quantity"), {name: "transfer"}, {name: "reference"}, {name: "import"}},
		`select e.id::text,e.booked::text,a.id::text,a.name,e.kind,e.amount::text,a.currency,coalesce(e.euro::text,''),e.category,e.note,e.symbol,e.quantity::text,coalesce(e.transfer::text,''),e.reference,coalesce(e.batch::text,'') from entries e join accounts a on a.id=e.account where a.space=$1 order by e.booked,e.id`},
	{"imports", text("id", "account", "provider", "created"),
		`select b.id::text,a.name,b.provider,to_char(b.created at time zone 'UTC',` + utc + `) from batches b join accounts a on a.id=b.account where a.space=$1 order by b.created,b.id`},
	{"budgets", append(text("month", "category"), num("limit")),
		`select month::text,category,amount::text from budgets where space=$1 order by month,category`},
	{"goals", []column{{name: "name"}, num("target"), num("saved"), {name: "due"}},
		`select name,target::text,saved::text,coalesce(due::text,'') from goals where space=$1 order by name`},
	{"instruments", text("symbol", "ticker", "currency"),
		`select symbol,ticker,currency from instruments where space=$1 order by symbol`},
	{"prices", []column{{name: "symbol"}, {name: "date"}, num("price"), {name: "currency"}, {name: "source"}},
		`select symbol,day::text,price::text,currency,source from prices where space=$1 order by symbol,day,source`},
	{"news_keywords", text("symbol", "keywords"),
		`select symbol,keywords from news_aliases where space=$1 order by symbol`},
	{"broker_snapshots", []column{{name: "account"}, {name: "date"}, {name: "fetched"}, {name: "valued"}, num("invested"), num("cash"), {name: "holdings"}},
		`select a.name,s.day::text,to_char(s.fetched at time zone 'UTC',` + utc + `),coalesce(to_char(s.valuation_time at time zone 'UTC',` + utc + `),''),s.invested::text,s.cash::text,s.holdings::text from scalable_snapshots s join accounts a on a.id=s.account where a.space=$1 order by a.name,s.day`},
}

func collectTables(ctx context.Context, tx pgx.Tx, space string) ([]table, error) {
	out := make([]table, 0, len(exports))
	for _, e := range exports {
		rows, err := tx.Query(ctx, e.sql, space)
		if err != nil {
			return nil, err
		}
		values, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) ([]string, error) {
			row := make([]string, len(e.columns))
			ptrs := make([]any, len(row))
			for i := range row {
				ptrs[i] = &row[i]
			}
			return row, r.Scan(ptrs...)
		})
		if err != nil {
			return nil, err
		}
		out = append(out, table{e.name, e.columns, values})
	}
	return out, nil
}

// Spreadsheet apps evaluate text starting with these characters as formulas.
func defuse(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func writeCSV(w io.Writer, tables []table) error {
	z := zip.NewWriter(w)
	for _, t := range tables {
		f, err := z.Create(t.name + ".csv")
		if err != nil {
			return err
		}
		c := csv.NewWriter(f)
		header := make([]string, len(t.columns))
		for i, col := range t.columns {
			header[i] = col.name
		}
		c.Write(header)
		for _, row := range t.rows {
			record := make([]string, len(row))
			for i, v := range row {
				if t.columns[i].number {
					record[i] = v
				} else {
					record[i] = defuse(v)
				}
			}
			c.Write(record)
		}
		if c.Flush(); c.Error() != nil {
			return c.Error()
		}
	}
	return z.Close()
}

func cellRef(col, row int) string {
	name := ""
	for col++; col > 0; col = (col - 1) / 26 {
		name = string(rune('A'+(col-1)%26)) + name
	}
	return name + strconv.Itoa(row)
}

const xmlHeader = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"

func writeXLSX(w io.Writer, tables []table) error {
	z := zip.NewWriter(w)
	put := func(name, body string) error {
		f, err := z.Create(name)
		if err == nil {
			_, err = io.WriteString(f, xmlHeader+body)
		}
		return err
	}
	var types, sheets, rels strings.Builder
	for i, t := range tables {
		n := i + 1
		fmt.Fprintf(&types, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, n)
		fmt.Fprintf(&sheets, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, t.name, n, n)
		fmt.Fprintf(&rels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, n, n)
	}
	styles := len(tables) + 1
	parts := []struct{ name, body string }{
		{"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>` + types.String() + `</Types>`},
		{"_rels/.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`},
		{"xl/workbook.xml", `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>` + sheets.String() + `</sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + rels.String() + fmt.Sprintf(`<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`, styles) + `</Relationships>`},
		// Style 1 is the bold header row.
		{"xl/styles.xml", `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><fonts count="2"><font/><font><b/></font></fonts><fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills><borders count="1"><border/></borders><cellStyleXfs count="1"><xf/></cellStyleXfs><cellXfs count="2"><xf/><xf fontId="1" applyFont="1"/></cellXfs></styleSheet>`},
	}
	for _, p := range parts {
		if err := put(p.name, p.body); err != nil {
			return err
		}
	}
	for i, t := range tables {
		var b bytes.Buffer
		b.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" state="frozen"/></sheetView></sheetViews><sheetData>`)
		inline := func(ref, v string, style string) {
			fmt.Fprintf(&b, `<c r="%s" t="inlineStr"%s><is><t xml:space="preserve">`, ref, style)
			xml.EscapeText(&b, []byte(v))
			b.WriteString(`</t></is></c>`)
		}
		b.WriteString(`<row r="1">`)
		for c, col := range t.columns {
			inline(cellRef(c, 1), col.name, ` s="1"`)
		}
		b.WriteString(`</row>`)
		for r, row := range t.rows {
			fmt.Fprintf(&b, `<row r="%d">`, r+2)
			for c, v := range row {
				switch {
				case v == "":
				case t.columns[c].number:
					fmt.Fprintf(&b, `<c r="%s"><v>%s</v></c>`, cellRef(c, r+2), v)
				default:
					inline(cellRef(c, r+2), v, "")
				}
			}
			b.WriteString(`</row>`)
		}
		b.WriteString(`</sheetData></worksheet>`)
		if err := put(fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1), b.String()); err != nil {
			return err
		}
	}
	return z.Close()
}

var formats = map[string]struct {
	write       func(io.Writer, []table) error
	contentType string
	extension   string
}{
	"csv":  {writeCSV, "application/zip", "zip"},
	"xlsx": {writeXLSX, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "xlsx"},
}

type download struct {
	name, contentType string
	body              []byte
}

func render(ctx context.Context, tx pgx.Tx, space, format string) ([]byte, error) {
	f, ok := formats[format]
	if !ok {
		return nil, invalid("Choose csv or xlsx")
	}
	tables, err := collectTables(ctx, tx, space)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err = f.write(&buf, tables); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (q *request) export() (any, error) {
	format := q.r.URL.Query().Get("format")
	body, err := render(q, q.tx, q.space, format)
	if err != nil {
		return nil, err
	}
	f := formats[format]
	return download{fmt.Sprintf("open-wallet-%s.%s", today(q.zone), f.extension), f.contentType, body}, nil
}

// Export writes all financial data of a space for operators with database access.
func Export(ctx context.Context, db *pgxpool.Pool, w io.Writer, space, format string) error {
	if !uuid.MatchString(space) {
		return errors.New("space must be a UUID")
	}
	var body []byte
	err := pgx.BeginTxFunc(ctx, db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, "select exists(select from spaces where id=$1)", space).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return errors.New("space not found")
		}
		var err error
		body, err = render(ctx, tx, space, format)
		return err
	})
	if err != nil {
		return err
	}
	_, err = w.Write(body)
	return err
}
