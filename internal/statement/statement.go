// Package statement converts local account statements to uncommitted ledger rows.
package statement

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

type Options struct {
	Provider   string            `json:"provider"`
	Delimiter  string            `json:"delimiter"`
	DateFormat string            `json:"dateFormat"`
	Decimal    string            `json:"decimal"`
	Columns    map[string]string `json:"columns"`
}

type Result struct {
	Rows     []Row    `json:"rows"`
	Issues   []string `json:"issues"`
	Headers  []string `json:"headers"`
	Provider string   `json:"provider"`
}

type Row struct {
	Date      string `json:"date"`
	Kind      string `json:"kind"`
	Amount    string `json:"amount"`
	Currency  string `json:"currency"`
	Note      string `json:"note"`
	Category  string `json:"category"`
	Reference string `json:"reference"`
	Symbol    string `json:"symbol"`
	Quantity  string `json:"quantity"`
	Balance   string `json:"balance"`
	Fee       string `json:"fee,omitempty"`
	Tax       string `json:"tax,omitempty"`
}

const (
	maxBytes = 8 << 20
	maxRows  = 25000
)

// Parse returns file/option errors separately from rejected records in Issues.
// It does not persist the input or perform network access.
func Parse(ctx context.Context, data []byte, options Options) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if len(data) == 0 || len(data) > maxBytes {
		return Result{}, errors.New("statement must be non-empty and at most 8 MiB")
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if options.Provider == "" {
		options.Provider = "auto"
	}
	switch options.Provider {
	case "auto", "csv", "scalable", "revolut", "trade-republic":
	default:
		return Result{}, errors.New("unknown statement provider")
	}
	r := Result{Rows: []Row{}, Issues: []string{}, Headers: []string{}, Provider: options.Provider}
	if bytes.HasPrefix(data, []byte("%PDF-")) {
		if r.Provider != "auto" && r.Provider != "trade-republic" {
			return Result{}, errors.New("PDF import requires a Trade Republic account statement")
		}
		r.Provider = "trade-republic"
		text, err := extractPDF(ctx, data)
		if err != nil {
			return Result{}, err
		}
		err = parseAccount(ctx, text, &r)
		return r, err
	}
	if r.Provider == "trade-republic" {
		return Result{}, errors.New("expected a Trade Republic account statement PDF")
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return Result{}, errors.New("CSV input must be UTF-8 text")
	}
	err := parseCSV(ctx, data, options, &r)
	return r, err
}

var (
	numberPattern   = regexp.MustCompile(`^-?[0-9]{1,18}(\.[0-9]{1,12})?$`)
	symbolPattern   = regexp.MustCompile(`^[A-Z0-9][A-Z0-9._-]{0,39}$`)
	currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)
)

// decimal accepts grouping only on the integer side. A lone separator is
// decimal unless a different decimal character was explicitly selected.
func decimal(raw, sep string) (string, error) {
	bad := errors.New("invalid decimal")
	if len(raw) > 64 {
		return "", bad
	}
	raw = strings.TrimSpace(raw)
	sign := ""
	if strings.HasPrefix(raw, "-") || strings.HasPrefix(raw, "+") {
		if raw[0] == '-' {
			sign = "-"
		}
		raw = raw[1:]
	}
	if sep == "" {
		sep = "."
		if strings.LastIndex(raw, ",") > strings.LastIndex(raw, ".") {
			sep = ","
		}
	}
	thousands := ","
	if sep == "," {
		thousands = "."
	}
	whole, fraction, point := strings.Cut(raw, sep)
	if point && (fraction == "" || strings.ContainsAny(fraction, ",.")) {
		return "", bad
	}
	groups := strings.Split(whole, thousands)
	if len(groups) > 1 {
		if len(groups[0]) < 1 || len(groups[0]) > 3 {
			return "", bad
		}
		for _, group := range groups[1:] {
			if len(group) != 3 {
				return "", bad
			}
		}
	}
	whole = strings.Join(groups, "")
	if whole == "" || strings.ContainsAny(whole+fraction, "+-") {
		return "", bad
	}
	n := sign + whole
	if point {
		n += "." + fraction
	}
	if !numberPattern.MatchString(n) {
		return "", bad
	}
	return canonical(n), nil
}

func canonical(n string) string {
	negative := strings.HasPrefix(n, "-")
	n = strings.TrimLeft(strings.TrimPrefix(n, "-"), "0")
	if strings.Contains(n, ".") {
		n = strings.TrimSuffix(strings.TrimRight(n, "0"), ".")
	}
	if n == "" {
		return "0"
	}
	if n[0] == '.' {
		n = "0" + n
	}
	if negative {
		return "-" + n
	}
	return n
}

func (r *Result) record(index int, row Row, err error) {
	if err == nil {
		switch {
		case row.Amount == "0" || !numberPattern.MatchString(row.Amount) || row.Amount[0] == '-':
			err = errors.New("expected a positive amount")
		case (r.Provider != "csv" || row.Currency != "") && (!currencyPattern.MatchString(row.Currency) || row.Currency == "XXX"):
			err = errors.New("expected a three-letter currency code")
		case len(row.Note) > 500 || len(row.Category) > 100 || len(row.Reference) > 500:
			err = errors.New("description, category or reference too long")
		case row.Kind == "buy" || row.Kind == "sell":
			if !symbolPattern.MatchString(row.Symbol) || !numberPattern.MatchString(row.Quantity) ||
				row.Quantity == "0" || row.Quantity[0] == '-' {
				err = errors.New("trade requires a symbol and positive quantity")
			}
		}
	}
	if err != nil {
		r.Issues = append(r.Issues, fmt.Sprintf("Row %d: %v", index, err))
	} else {
		r.Rows = append(r.Rows, row)
	}
}

func outflow(kind string) bool {
	switch kind {
	case "expense", "buy", "fee", "tax", "transfer-out":
		return true
	}
	return false
}

func kind(name string, debit bool) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "card payment", "kartenzahlung", "card transaction", "kartentransaktion", "payment", "zahlung", "cash", "atm", "refund", "card refund", "erstattung":
		if debit {
			return "expense"
		}
		return "income"
	case "income", "einnahme", "credit", "gutschrift", "cashback", "reward", "referral", "prämie":
		return "income"
	case "expense", "ausgabe", "debit", "lastschrift", "direct debit":
		return "expense"
	case "buy", "kauf", "savings plan", "savings plan execution", "sparplan", "sparplanausführung":
		return "buy"
	case "sell", "verkauf":
		return "sell"
	case "dividend", "dividende", "distribution", "ausschüttung", "erträge", "dividends":
		return "dividend"
	case "interest", "interest payment", "zinszahlung", "zinsen", "zins":
		return "interest"
	case "fee", "fees", "gebühr", "gebühren":
		return "fee"
	case "tax", "taxes", "steuer", "steuern":
		return "tax"
	case "transfer-in", "deposit", "einzahlung", "topup", "top up", "top-up", "aufladung":
		return "transfer-in"
	case "transfer-out", "withdrawal", "auszahlung", "payout":
		return "transfer-out"
	case "transfer", "bank transfer", "überweisung", "banküberweisung", "exchange", "umtausch":
		if debit {
			return "transfer-out"
		}
		return "transfer-in"
	}
	return ""
}
