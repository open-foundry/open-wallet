package statement

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

func TestRevolut(t *testing.T) {
	data := "\ufeffType,Product,Started Date,Completed Date,Description,Amount,Fee,Currency,State,Balance\r\n" +
		"Card Payment,Current,2025-01-02 19:20:13,2025-01-03 10:00:00,\"Local, Shop\",-22.31,0.13,eur,COMPLETED,-1.04\r\n" +
		"Transfer,Current,2025-02-01,,Incoming,40,0,EUR,PENDING,\r\n" +
		"TOPUP,Current,2025-03-03,,Reserve,300.00,0,EUR,COMPLETED,298.96"
	got, err := Parse(t.Context(), []byte(data), Options{})
	if err != nil || got.Provider != "revolut" || len(got.Rows) != 2 || len(got.Issues) != 1 {
		t.Fatalf("Parse = %+v, %v", got, err)
	}
	want := Row{Date: "2025-01-03", Kind: "expense", Amount: "22.31", Fee: "0.13", Currency: "EUR", Note: "Local, Shop", Balance: "-1.04"}
	if got.Rows[0] != want || got.Rows[1].Kind != "transfer-in" || got.Rows[1].Date != "2025-03-03" {
		t.Errorf("wrong movements: %+v", got.Rows)
	}
}

func TestScalable(t *testing.T) {
	data := `date;time;status;reference;description;assetType;type;isin;shares;price;amount;fee;tax;currency
2025-02-01;12:33:44;Executed;r1;Test fund;Security;Savings Plan;DE000FAKE123;0,100000000001;100;-10,00;0,99;0;EUR
2025-02-06;12:00:00;Executed;r2;Test fund;Security;Sell;DE000FAKE123;10;125;1.250,00;1;2,30;EUR
2025-02-07;12:00:00;Ausgeführt;r3;Test fund;Security;Ausschüttung;DE000FAKE123;10;;11,00;;2,01;EUR
2025-02-10;11:00:00;Cancelled;r4;Test fund;Security;Buy;DE000FAKE123;10;125;-1250;1;;EUR
2025-02-11;11:00:00;Executed;r5;Test fund;Security;Buy;DE000FAKE123;;125;-1250;1;;EUR`
	got, err := Parse(t.Context(), []byte(data), Options{Provider: "auto"})
	if err != nil || got.Provider != "scalable" || len(got.Rows) != 3 || len(got.Issues) != 2 {
		t.Fatalf("Parse = %+v, %v", got, err)
	}
	if r := got.Rows[0]; r.Kind != "buy" || r.Amount != "10" || r.Fee != "0.99" || r.Quantity != "0.100000000001" || r.Symbol != "DE000FAKE123" || r.Reference != "r1" {
		t.Errorf("buy = %+v", r)
	}
	if r := got.Rows[1]; r.Kind != "sell" || r.Amount != "1250" || r.Fee != "1" || r.Tax != "2.3" {
		t.Errorf("sell = %+v", r)
	}
	if r := got.Rows[2]; r.Kind != "dividend" || r.Amount != "11" || r.Tax != "2.01" || r.Quantity != "" || r.Symbol != "" {
		t.Errorf("dividend = %+v", r)
	}
}

func TestMapping(t *testing.T) {
	data := []byte("When|What|Change|Balance\n03/01/2024|\"New\nbook\"|-1,143.50|2,333\n02/29/2023|bad date|50|0\n02/29/2024|bad amount|2,34.5|0\n03/01/2024|short\n")
	unmapped, err := Parse(t.Context(), data, Options{})
	if err != nil || len(unmapped.Headers) != 4 || len(unmapped.Issues) == 0 {
		t.Fatalf("missing mapping: %+v, %v", unmapped, err)
	}

	got, err := Parse(t.Context(), data, Options{
		Provider: "csv", Delimiter: "|", DateFormat: "MM/DD/YYYY", Decimal: ".",
		Columns: map[string]string{"date": "When", "amount": "Change", "note": "What"},
	})
	want := Row{Date: "2024-03-01", Kind: "expense", Amount: "1143.5", Note: "New\nbook", Balance: "2333"}
	if err != nil || len(got.Rows) != 1 || got.Rows[0] != want || len(got.Issues) != 3 {
		t.Fatalf("Parse = %+v, %v", got, err)
	}
}

func TestLocalizedRevolut(t *testing.T) {
	data := `Typ;Produkt;Startdatum;Abschlussdatum;Beschreibung;Betrag;Gebühr;Währung;Status;Kontostand
Kartenzahlung;Konto;01.04.2025;02.04.2025;Café;-3,12;0;EUR;Abgeschlossen;8,88
Zinsen;Konto;02.04.2025;03.04.2025;Korrektur;-1,00;0;EUR;Abgeschlossen;7,88`
	got, err := Parse(t.Context(), []byte(data), Options{})
	if err != nil || got.Provider != "revolut" || len(got.Rows) != 1 || len(got.Issues) != 1 || got.Rows[0].Amount != "3.12" {
		t.Fatalf("Parse = %+v, %v", got, err)
	}
}

func TestSidesAndBadNumbers(t *testing.T) {
	data := `Buchungsdatum;Soll;Haben;Währung
31.12.2024;0,01;;EUR
02.01.2025;;1.010,11;EUR
03.01.2025;10;20;EUR
04.01.2025;1e5;;EUR
04.01.2025;0,00;;EUR
04.01.2025;--1;;EUR
04.01.2025;1,2,3;;EUR`
	got, err := Parse(t.Context(), []byte(data), Options{})
	if err != nil || len(got.Rows) != 2 || got.Rows[0].Kind != "expense" || got.Rows[1].Kind != "income" || got.Rows[1].Amount != "1010.11" || len(got.Issues) != 5 {
		t.Fatalf("Parse = %+v, %v", got, err)
	}
}

func TestLimitsAndCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Parse(ctx, []byte("date,amount\n"), Options{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("wanted cancellation, got %v", err)
	}
	if _, err := Parse(t.Context(), make([]byte, maxBytes+1), Options{}); err == nil {
		t.Fatal("oversized file accepted")
	}
	if _, err := Parse(t.Context(), []byte("%PDF-1.7\n"), Options{Provider: "csv"}); err == nil {
		t.Fatal("PDF accepted as CSV")
	}
}

func TestTradeRepublicLayout(t *testing.T) {
	text := `TRADE REPUBLIC BANK GMBH
KONTOÜBERSICHT
Cashkonto 1.000,00 € 12,00 € 5,00 € 1.007,00 €
UMSATZÜBERSICHT
DATUM TYP BESCHREIBUNG ZAHLUNGSEINGANG ZAHLUNGSAUSGANG SALDO
01 März
   Zinszahlung    Sparen  2,00 € 1.002,00 €
2025
02 März   Savings plan execution DE000FAKE123 Test
            Handel 5,00 € 997,00 €
2025       quantity: 0.01234
Trade Republic Bank GmbH
Seite 1 von 2
DATUM TYP BESCHREIBUNG ZAHLUNGSEINGANG ZAHLUNGSAUSGANG SALDO
03 März 2025 Überweisung Alice 10,00 € 1.007,00 €
04 März 2025 Handel Test DE000FAKE123 1,00 € 1.006,00 €
05 März 2025 Kartentransaktion Shop 2,00 € 1.003,00 €
BARMITTELÜBERSICHT`
	var got Result
	err := parseAccount(t.Context(), text, &got)
	if err != nil || len(got.Rows) != 3 || len(got.Issues) != 2 {
		t.Fatalf("transactions = %+v, %v", got, err)
	}
	if got.Rows[0].Kind != "interest" || got.Rows[0].Date != "2025-03-01" || got.Rows[1].Kind != "buy" ||
		got.Rows[1].Quantity != "0.01234" || got.Rows[1].Symbol != "DE000FAKE123" || got.Rows[2].Kind != "transfer-in" {
		t.Errorf("wrong transactions: %+v", got.Rows)
	}
}

func TestTradeRepublicPDF(t *testing.T) {
	for _, tool := range []string{"pdfinfo", "pdftotext"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip("poppler-utils not installed")
		}
	}
	pdf := textPDF([]string{
		"TRADE REPUBLIC BANK",
		"ACCOUNT TRANSACTIONS",
		"DATE TYPE DESCRIPTION MONEY IN MONEY OUT BALANCE",
		`10 Apr 2025 Transfer Deposit accepted: Example    \200500.00    \200500.00`,
		`11 Apr 2025 Trade Buy trade DE000FAKE123 Example, quantity: 3   \20030.00    \200470.00`,
		`12 Apr 2025 Transfer Transfer to Sam   \20060.00    \200410.00`,
	})
	got, err := Parse(t.Context(), pdf, Options{})
	if err != nil || got.Provider != "trade-republic" || len(got.Rows) != 3 || got.Rows[2].Kind != "transfer-out" || got.Rows[2].Balance != "410" {
		t.Fatalf("PDF = %+v, %v", got, err)
	}
}

// Construct an in-memory synthetic single-page PDF with an explicit xref.
func textPDF(lines []string) []byte {
	var body strings.Builder
	body.WriteString("BT /F1 10 Tf 40 750 Td\n")
	for _, line := range lines {
		fmt.Fprintf(&body, "(%s) Tj 0 -16 Td\n", line)
	}
	body.WriteString("ET\n")
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Count 1 /Kids [3 0 R] >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", body.Len(), body.String()),
	}
	var out, xref strings.Builder
	out.WriteString("%PDF-1.4\n")
	for i, object := range objects {
		fmt.Fprintf(&xref, "%010d 00000 n \n", out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	fmt.Fprintf(&out, "xref\n0 6\n0000000000 65535 f \n%strailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xref.String(), out.Len())
	return []byte(out.String())
}
