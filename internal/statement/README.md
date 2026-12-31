# Local statement parsing

`statement.Parse(ctx, data, options)` returns rows in file order, rejected records
in `Issues`, CSV `Headers` and the selected `Provider`. A non-nil error means
the file or options could not be processed: discard any partial result. A missing
date or amount mapping returns headers and an issue so the caller can remap.
CSV numbers count logical records starting with the header at 1; PDF numbers
count candidate transactions starting at 1.

This package does not upload, store, deduplicate, convert currencies or commit
anything. **Review dates, signs, fees, transfers and closing balances before
booking.** A transfer classification does not establish that both accounts
belong to the same person or pair two legs.

## Targeted native layouts and evidence

These are best-effort adapters, **not** vendor-certified specifications. The
tests use invented transactions and an in-memory synthetic PDF, not customer
files. Export versions, localized labels and PDF text order vary.

* **`revolut` — personal account statement CSV.** The community
  [Revolut Toolkit](https://github.com/lastunicorn/revolut-toolkit) and
  [MoneyMoney importer documentation](https://github.com/xhain/moneymoney-revolut#csv-format)
  describe Type, Started/Completed Date, Description, Amount, Fee, Currency,
  State and Balance. Prefer the completion date, falling back to the start date
  when absent. Card movements use the sign; top-ups, transfers and exchanges
  become transfer legs. German aliases such as `Startdatum`, `Abschlussdatum`,
  `Betrag` and `Kartenzahlung` are best effort, not a verified localized schema.
  No Business, securities or crypto export adapter.
* **`scalable` — Broker transactions CSV**, not portfolio holdings. See the
  [Scalable export FAQ](https://help.scalable.capital/en/account-management-f3197dc7/can-i-export-information-about-my-portfolio-such-as-a-cs-4f77cde3)
  and [community schema and gross amount discussion](https://forum.portfolio-performance.info/t/csv-import-von-scalable-capital/30113).
  Target: semicolon-separated English field names with German decimal commas,
  including `date`, `status`, `reference`, `description`, `assetType`, `type`,
  `isin`, `shares`, `amount`, `fee`, `tax`, `currency`. Also accepts point
  decimals and selected German aliases. Savings plans are buys. Trades need
  a symbol and nonzero quantity; non-trades do not carry position units.
* **`trade-republic` — EUR account statement PDF** with selectable text.
  Community descriptions of the [German](https://forum.portfolio-performance.info/t/pdf-import-from-trade-republic/24425/108)
  and [English](https://forum.portfolio-performance.info/t/pdf-import-from-trade-republic/24425/72)
  tables show the **Umsatzübersicht / Account Transactions** columns: date,
  type, description, money in, money out and balance. Supports abbreviated
  month names, wrapped years and descriptions, and repeated table headers.
  Expects German `1.234,56 €` or English `€1,234.56` amounts. Uses the change
  from the opening or preceding balance to determine direction and rejects
  inconsistent movements. Without a prior balance, uses recognizable labels
  and rejects ambiguous transfers/trades. Trades need a printed ISIN and
  labelled quantity. Older statements without units, changed column layouts,
  split rows across pages, individual confirmations, scans and Trade Republic
  CSV exports are outside this adapter.

Native CSV rows require a recognized completed/executed state. Unknown types,
pending/cancelled rows, zero movements and sign conflicts are issues, not
bookings. The adapters assume signed gross cash movement **minus** separately
listed fee and tax (positive means withheld). The ledger books charges separately
so they count as expenses even on trades. Check this assumption for
your export. If already net, disable those column mappings or use `csv`.

## CSV options

Use UTF-8 (optional BOM) with a unique, nonempty header per column. Example:

```json
{
  "provider": "csv",
  "delimiter": ";",
  "dateFormat": "DD.MM.YYYY",
  "decimal": ",",
  "columns": {"date":"Buchungstag","amount":"Umsatz","note":"Text","kind":""}
}
```

* `provider`: empty or `auto` detects a PDF or provider-specific CSV headers,
  falling back to `csv`. Force `csv` for generic data. CSV options do not
  apply to PDFs.
* `delimiter`: empty/`auto`, `,`, `;`, `|`, tab or `tab`. `decimal`: empty/`auto`,
  `.` or `,`. Auto treats the last punctuation mark as decimal, so `1,234`
  means 1.234; explicitly select `.` to read it as 1234. Grouping must use
  the other character in groups of three. No floats, exponents or rounding;
  up to 18 integer and 12 fractional digits.
* `dateFormat`: empty/`auto` tries ISO, German dotted and day-first dates.
  Use `MM/DD/YYYY` for US dates. Also accepts `iso`, `ymd`, `dmy`, `mdy`
  or a Go time layout. ISO timestamps retain the date as printed.
* `columns`: logical name → case-insensitive header; an empty value turns
  off the alias. Keys are `date`, `kind`, `amount`, `currency`, `note`,
  `category`, `reference`, `symbol`, `quantity`, `balance`, `debit`,
  `credit`, `state`, `fee`, `tax`. Need a date and a signed amount or exactly
  one populated debit/credit. Generic CSV without currency leaves it blank
  for the destination account. Without a kind, negative means expense and
  positive income. With an explicit kind, generic positive values can be
  magnitudes. `balance` is the optional signed post-transaction balance.

## Limits and verification

Go 1.26 standard library only. PDF processing additionally needs local
`pdfinfo` and `pdftotext` (`poppler-utils`) on PATH. Input goes through stdin,
no shell, OCR, network or application-created files. Limits: 8 MiB input,
25,000 records, 128 CSV columns, 500,000 candidate CSV separators, 120 PDF
pages, 64 KiB metadata, 8 MiB extracted text and a shared 10-second extraction
timeout. These are not OS memory limits for Poppler; deploy with appropriate
process/container limits. The host application may impose smaller limits.

Run `go test ./internal/statement` in the [dev container](../../README.md#dev-container),
which includes Poppler for the PDF integration test.
