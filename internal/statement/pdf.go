package statement

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math/big"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type limitedBuffer struct {
	buf   bytes.Buffer
	limit int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.buf.Len() {
		return 0, errors.New("PDF output exceeds limit")
	}
	return b.buf.Write(p)
}

func extractPDF(ctx context.Context, data []byte) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	run := func(limit int, tool string, args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, tool, args...)
		output := &limitedBuffer{limit: limit}
		cmd.Stdin, cmd.Stdout = bytes.NewReader(data), output
		cmd.Env = []string{"LC_ALL=C"}
		cmd.WaitDelay = time.Second
		if err := cmd.Run(); err != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			if errors.Is(err, exec.ErrNotFound) {
				return "", errors.New("PDF import requires poppler-utils")
			}
			return "", fmt.Errorf("%s failed: check PDF validity, encryption and size", tool)
		}
		return output.buf.String(), nil
	}
	info, err := run(64<<10, "pdfinfo", "-")
	if err != nil {
		return "", err
	}
	pages := 0
	for line := range strings.Lines(info) {
		if value, ok := strings.CutPrefix(line, "Encrypted:"); ok && strings.HasPrefix(strings.TrimSpace(value), "yes") {
			return "", errors.New("encrypted PDFs are not supported")
		}
		if n, ok := strings.CutPrefix(line, "Pages:"); ok {
			pages, _ = strconv.Atoi(strings.TrimSpace(n))
		}
	}
	if pages < 1 || pages > 120 {
		return "", errors.New("PDF must have 1–120 pages")
	}
	return run(maxBytes, "pdftotext", "-layout", "-enc", "UTF-8", "-l", strconv.Itoa(pages), "-", "-")
}

// Both statement balances have at most 12 fractional digits.
func subtract(a, b string) string {
	x, _ := new(big.Rat).SetString(a)
	y, _ := new(big.Rat).SetString(b)
	return canonical(x.Sub(x, y).FloatString(12))
}

var (
	dayStart  = regexp.MustCompile(`(?i)^([0-9]{1,2})\.?(?:\s+(jan|feb|märz?|maerz|mrz|mar|apr|mai|may|juni?|juli?|aug|sept?|okt|oct|nov|dez|dec)\.?(?:\s+|$)|$)`)
	yearStart = regexp.MustCompile(`^(20[0-9]{2})(?:\s+|$)`)
	euroDE    = regexp.MustCompile(`(-?[0-9][0-9.]*,[0-9]{2})\s*€`)
	euroEN    = regexp.MustCompile(`€\s*(-?[0-9][0-9,]*\.[0-9]{2})`)
	isin      = regexp.MustCompile(`\b[A-Z]{2}[A-Z0-9]{9}[0-9]\b`)
	units     = regexp.MustCompile(`(?i)(?:quantity|stück|anzahl|menge):\s*([0-9]+(?:[.,][0-9]+)?)`)
	trType    = regexp.MustCompile(`(?i)^(trade|handel|transfer|überweisung|zinszahlung|interest payment|interest|kartentransaktion|card transaction|card payment|gebühren|fee[s]?|prämie|reward|referral|erträge|dividend[s]?|tax(?:es)?|steuern?|direct debit|lastschrift)(?:\s+|$)`)
)

func compact(s string) string { return strings.Join(strings.Fields(s), " ") }

// Poppler's layout mode preserves row order but the date, type and description
// may each occupy different lines. Group by the day in the left-hand column.
func parseAccount(ctx context.Context, text string, result *Result) error {
	if !strings.Contains(strings.ToUpper(text), "TRADE REPUBLIC") {
		return errors.New("expected a text-based Trade Republic PDF (no OCR)")
	}
	active, german := false, false
	var block []string
	previous := ""
	count := 0
	flush := func() {
		if len(block) == 0 {
			return
		}
		count++
		row, err := accountRow(block, german, previous)
		previous = row.Balance
		result.record(count, row, err)
		block = block[:0]
	}
	for raw := range strings.Lines(strings.ReplaceAll(text, "\f", "\n\f\n")) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if len(raw) > 16384 || len(block) > 32 || count > maxRows {
			return errors.New("PDF transaction table exceeds limits")
		}
		line := compact(raw)
		upper := strings.ToUpper(line)
		if strings.Contains(raw, "\f") || strings.HasPrefix(upper, "TRADE REPUBLIC BANK") ||
			strings.HasPrefix(upper, "PAGE ") || strings.HasPrefix(upper, "SEITE ") ||
			strings.HasPrefix(upper, "BARMITTELÜBERSICHT") || strings.HasPrefix(upper, "CASH OVERVIEW") ||
			strings.HasPrefix(upper, "GENERATED ON ") || strings.HasPrefix(upper, "ERSTELLT AM ") {
			flush()
			active = false
			continue
		}
		switch upper {
		case "":
			continue
		case "DATE TYPE DESCRIPTION MONEY IN MONEY OUT BALANCE", "DATUM TYP BESCHREIBUNG ZAHLUNGSEINGANG ZAHLUNGSAUSGANG SALDO":
			flush()
			active, german = true, strings.HasPrefix(upper, "DATUM")
			continue
		}
		if !active {
			if count == 0 {
				for _, money := range []*regexp.Regexp{euroEN, euroDE} {
					if summary := money.FindAllStringSubmatch(line, 5); len(summary) == 4 {
						previous, _ = decimal(summary[0][1], "")
					}
				}
			}
			continue
		}
		if dayStart.MatchString(line) {
			flush()
		}
		block = append(block, line)
	}
	flush()
	if count > maxRows {
		return errors.New("too many statement rows")
	}
	if count == 0 {
		return errors.New("no supported account transactions table in PDF")
	}
	return nil
}

func accountRow(lines []string, german bool, previous string) (Row, error) {
	row := Row{Currency: "EUR"}
	money := euroEN
	if german {
		money = euroDE
	}
	text := strings.Join(lines, "\n")
	values := money.FindAllStringSubmatch(text, -1)
	if len(values) != 2 {
		return row, errors.New("expected one EUR movement and closing balance")
	}
	var err error
	row.Balance, err = decimal(values[1][1], "")
	if err != nil {
		return row, errors.New("invalid closing balance")
	}
	row.Amount, err = decimal(values[0][1], "")
	if err != nil {
		return row, errors.New("invalid movement")
	}
	text = money.ReplaceAllString(text, "")
	date := dayStart.FindStringSubmatch(text)
	if date == nil || date[2] == "" {
		return row, errors.New("unrecognized statement date")
	}
	month := strings.ToLower(date[2])
	switch month {
	case "mär", "märz", "maerz", "mrz":
		month = "mar"
	case "mai":
		month = "may"
	case "juni", "juli":
		month = month[:3]
	case "okt":
		month = "oct"
	case "dez":
		month = "dec"
	case "sept":
		month = "sep"
	}
	var year, label string
	var description []string
	for _, line := range strings.Split(text[len(date[0]):], "\n") {
		line = strings.TrimSpace(line)
		if y := yearStart.FindStringSubmatch(line); year == "" && y != nil {
			year = y[1]
			line = line[len(y[0]):]
		}
		if match := trType.FindStringSubmatch(line); label == "" && match != nil {
			label = strings.ToLower(match[1])
			line = line[len(match[0]):]
		}
		description = append(description, line)
	}
	t, err := time.Parse("2 Jan 2006", date[1]+" "+month+" "+year)
	if err != nil {
		return row, errors.New("invalid statement date")
	}
	row.Date, row.Note = t.Format(time.DateOnly), compact(strings.Join(description, " "))
	if label == "" {
		return row, errors.New("unknown statement transaction type")
	}
	// A PDF movement is unsigned. Use the exact balance change rather than
	// guessing based on the variable position of the amount on the page.
	debit := false
	if previous != "" {
		change := subtract(row.Balance, previous)
		if strings.TrimPrefix(change, "-") != row.Amount {
			return row, errors.New("movement disagrees with balance change")
		}
		debit = strings.HasPrefix(change, "-")
	} else {
		note := strings.ToLower(row.Note)
		switch {
		case strings.Contains(note, "deposit accepted"), strings.Contains(note, "einzahlung"), strings.Contains(note, "top up"), strings.Contains(note, "sell trade"), strings.Contains(note, "verkauf"):
		case strings.Contains(note, "payout"), strings.Contains(note, "auszahlung"), strings.Contains(note, "buy trade"), strings.Contains(note, "savings plan"), strings.Contains(note, "kauf"):
			debit = true
		case label == "transfer", label == "überweisung", label == "trade", label == "handel":
			return row, errors.New("ambiguous movement without previous balance")
		default:
			debit = true
		}
	}
	if label == "trade" || label == "handel" {
		row.Kind = "sell"
		if debit {
			row.Kind = "buy"
		}
		row.Symbol = isin.FindString(row.Note)
		if qty := units.FindStringSubmatch(row.Note); qty != nil {
			row.Quantity, _ = decimal(qty[1], "")
		}
	} else {
		row.Kind = kind(label, debit)
		if row.Kind == "" {
			return row, errors.New("unsupported transaction type")
		}
		if previous != "" && debit != outflow(row.Kind) {
			return row, errors.New("transaction type conflicts with balance change")
		}
	}
	return row, nil
}
