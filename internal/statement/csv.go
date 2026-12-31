package statement

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

var aliases = map[string][]string{
	"date":      {"completed date", "abschlussdatum", "abgeschlossen am", "date", "datum", "buchungsdatum", "booking date", "started date", "startdatum", "gestartet am"},
	"kind":      {"kind", "type", "typ", "art", "transaction type", "transaktionstyp"},
	"amount":    {"amount", "betrag", "wert", "value"},
	"credit":    {"credit", "haben", "money in", "zahlungseingang"},
	"debit":     {"debit", "soll", "money out", "zahlungsausgang"},
	"currency":  {"currency", "währung", "waehrung"},
	"note":      {"note", "description", "beschreibung", "verwendungszweck", "buchungstext", "memo"},
	"category":  {"category", "kategorie"},
	"reference": {"reference", "referenz", "transaction id", "transaction_id", "id"},
	"symbol":    {"symbol", "isin", "ticker"},
	"quantity":  {"quantity", "shares", "stück", "stückzahl", "anzahl", "anteile"},
	"balance":   {"balance", "saldo", "kontostand"},
	"state":     {"state", "status", "zustand"},
	"fee":       {"fee", "gebühr", "gebühren"},
	"tax":       {"tax", "steuer", "steuern"},
}

func delimiter(data []byte, option string) (rune, error) {
	switch option {
	case "", "auto":
		best, count := ',', 0
		for _, candidate := range ",;\t|" {
			reader := csv.NewReader(bytes.NewReader(data))
			reader.Comma = candidate
			if fields, err := reader.Read(); err == nil && len(fields) > count {
				best, count = candidate, len(fields)
			}
		}
		return best, nil
	case ",", ";", "|", "\t":
		return rune(option[0]), nil
	case "tab", `\t`:
		return '\t', nil
	}
	return 0, errors.New("unsupported CSV delimiter")
}

func parseCSV(ctx context.Context, data []byte, opt Options, result *Result) error {
	if len(opt.DateFormat) > 64 {
		return errors.New("date format too long")
	}
	switch opt.Decimal {
	case "auto":
		opt.Decimal = ""
	case "", ".", ",":
	default:
		return errors.New("decimal must be . or ,")
	}
	// Limit pathological input before encoding/csv allocates per-field slices.
	if bytes.Count(data, []byte(","))+bytes.Count(data, []byte(";"))+
		bytes.Count(data, []byte("\t"))+bytes.Count(data, []byte("|")) > 500000 {
		return errors.New("too many CSV separators")
	}
	delim, err := delimiter(data, opt.Delimiter)
	if err != nil {
		return err
	}
	reader := csv.NewReader(bytes.NewReader(data))
	reader.Comma = delim
	reader.TrimLeadingSpace = true
	headers, err := reader.Read()
	if err != nil || len(headers) < 2 || len(headers) > 128 {
		return errors.New("expected a CSV header with 2–128 columns")
	}
	result.Headers = headers
	index := make(map[string]int)
	for i, header := range headers {
		headers[i] = strings.TrimSpace(header)
		key := strings.ToLower(headers[i])
		if _, ok := index[key]; ok || key == "" || len(key) > 200 {
			return errors.New("expected distinct, non-empty CSV headers up to 200 bytes each")
		}
		index[key] = i
	}
	columns := make(map[string]int)
	for field, names := range aliases {
		for _, name := range names {
			if i, ok := index[name]; ok {
				columns[field] = i
				break
			}
		}
	}
	if result.Provider == "auto" {
		switch {
		case has(index, "started date", "state", "amount", "currency") ||
			has(index, "gestartet am", "status", "betrag", "währung") ||
			has(index, "startdatum", "status", "betrag", "währung"):
			result.Provider = "revolut"
		case has(index, "assettype", "isin", "shares", "status") ||
			has(index, "isin", "shares", "status", "type", "amount", "currency") ||
			has(index, "isin", "anteile", "status", "typ", "betrag", "währung"):
			result.Provider = "scalable"
		default:
			result.Provider = "csv"
		}
	}
	for key, header := range opt.Columns {
		if _, ok := aliases[key]; !ok {
			return errors.New("unknown CSV mapping field")
		}
		if header == "" {
			delete(columns, key)
			continue
		}
		i, ok := index[strings.ToLower(strings.TrimSpace(header))]
		if !ok {
			return fmt.Errorf("mapped %s column not found", key)
		}
		columns[key] = i
	}
	if !has(columns, "date") || !(has(columns, "amount") || has(columns, "credit") || has(columns, "debit")) {
		result.Issues = append(result.Issues, "Map date and amount (or debit/credit) columns")
		return nil
	}
	if result.Provider != "csv" && !has(columns, "state", "kind", "amount", "currency") {
		return errors.New("provider CSV requires type, status, amount and currency columns")
	}
	started := -1
	if result.Provider == "revolut" && opt.Columns["date"] == "" {
		for _, key := range []string{"started date", "startdatum", "gestartet am"} {
			if col, ok := index[key]; ok {
				started = col
				break
			}
		}
	}
	reader.ReuseRecord = true
	for i := 2; ; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		record, err := reader.Read()
		if err == io.EOF {
			return nil
		}
		if i > maxRows+1 {
			return errors.New("too many statement rows")
		}
		if errors.Is(err, csv.ErrFieldCount) {
			result.record(i, Row{}, errors.New("wrong number of columns"))
			continue
		}
		if err != nil {
			return fmt.Errorf("invalid CSV quoting in record %d", i)
		}
		get := func(key string) string {
			if col, ok := columns[key]; ok {
				if key == "date" && started >= 0 && strings.TrimSpace(record[col]) == "" {
					col = started
				}
				return strings.TrimSpace(record[col])
			}
			return ""
		}
		row, err := csvRow(get, opt, result.Provider, has(columns, "state"))
		result.record(i, row, err)
	}
}

func has(cols map[string]int, keys ...string) bool {
	for _, key := range keys {
		if _, ok := cols[key]; !ok {
			return false
		}
	}
	return true
}

func csvRow(get func(string) string, opt Options, provider string, checkState bool) (Row, error) {
	if checkState {
		switch strings.ToLower(get("state")) {
		case "completed", "executed", "booked", "settled", "abgeschlossen", "ausgeführt", "gebucht":
		default:
			return Row{}, errors.New("not a completed transaction")
		}
	}
	row := Row{
		Date: csvDate(get("date"), opt.DateFormat), Currency: strings.ToUpper(get("currency")),
		Note: get("note"), Category: get("category"), Reference: get("reference"),
	}
	if row.Date == "" {
		return Row{}, errors.New("invalid date")
	}
	amount, err := decimal(get("amount"), opt.Decimal)
	if get("amount") == "" {
		debit, credit := get("debit"), get("credit")
		if (debit == "") == (credit == "") {
			return Row{}, errors.New("expected amount or exactly one debit/credit")
		}
		amount, err = decimal(debit+credit, opt.Decimal)
		if credit != "" && strings.HasPrefix(amount, "-") {
			return Row{}, errors.New("negative credit")
		}
		if err == nil && debit != "" {
			amount = "-" + strings.TrimPrefix(amount, "-")
		}
	}
	if err != nil {
		return Row{}, errors.New("invalid amount")
	}
	if provider == "scalable" || provider == "revolut" {
		for _, field := range []string{"fee", "tax"} {
			if get(field) == "" {
				continue
			}
			charge, err := decimal(get(field), opt.Decimal)
			if err != nil {
				return Row{}, fmt.Errorf("invalid %s", field)
			}
			if strings.HasPrefix(charge, "-") {
				return Row{}, fmt.Errorf("expected positive %s withheld", field)
			}
			if charge == "0" {
				continue
			}
			if field == "fee" {
				row.Fee = charge
			} else {
				row.Tax = charge
			}
		}
	}
	debit := strings.HasPrefix(amount, "-")
	row.Kind = kind(get("kind"), debit)
	if row.Kind == "" || (get("kind") == "" && provider != "csv") {
		return Row{}, errors.New("unsupported transaction type")
	}
	if (provider != "csv" || debit) && debit != outflow(row.Kind) {
		return Row{}, errors.New("transaction type conflicts with amount sign")
	}
	row.Amount = strings.TrimPrefix(amount, "-")
	if row.Kind == "buy" || row.Kind == "sell" {
		row.Symbol = strings.ToUpper(get("symbol"))
		row.Quantity, err = decimal(get("quantity"), opt.Decimal)
		if err != nil {
			return Row{}, errors.New("invalid trade quantity")
		}
		row.Quantity = strings.TrimPrefix(row.Quantity, "-")
	}
	if get("balance") != "" {
		row.Balance, err = decimal(get("balance"), opt.Decimal)
		if err != nil {
			return Row{}, errors.New("invalid balance")
		}
	}
	return row, nil
}

func csvDate(s, format string) string {
	if len(s) > 96 {
		return ""
	}
	layouts := []string{time.DateOnly, "02.01.2006", "02/01/2006", "02.01.06", "02-01-2006"}
	switch strings.ToLower(format) {
	case "auto", "":
	case "iso", "ymd":
		layouts = []string{time.DateOnly}
	case "dmy":
		layouts = layouts[1:]
	case "mdy":
		layouts = []string{"01/02/2006", "01-02-2006"}
	default:
		layouts = []string{strings.NewReplacer("YYYY", "2006", "yyyy", "2006", "MM", "01", "mm", "01", "DD", "02", "dd", "02").Replace(format)}
	}
	for _, layout := range layouts {
		for _, suffix := range []string{"", " 15:04:05", " 15:04", "T15:04:05Z07:00", "T15:04:05"} {
			if t, err := time.Parse(layout+suffix, s); err == nil && t.Year() > 0 {
				return t.Format(time.DateOnly)
			}
		}
	}
	return ""
}
