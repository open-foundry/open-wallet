package wallet

import (
	"encoding/base64"
	"fmt"
	"github.com/shopspring/decimal"
	"openwallet/internal/statement"
	"strings"
)

type importRequest struct {
	Account string
	Data    []byte
	Options statement.Options
	Confirm string
	Skip    []int
	Batch   string
}
type previewRow struct {
	statement.Row
	Conflict string `json:"conflict"`
}

func (q *request) imports(route string) (any, error) {
	if route == "GET /batches" {
		return q.list(`select b.id::text,name,provider,created from batches b join accounts a on a.id=b.account where space=$1 order by created desc`, q.space)
	}
	var in importRequest
	if err := q.read(&in); err != nil {
		return nil, err
	}
	if route == "POST /undo" {
		if !uuid.MatchString(in.Batch) {
			return nil, invalid("Invalid batch")
		}
		if err := q.exec(`delete from entries where batch=$1 and account in(select id from accounts where space=$2)`, in.Batch, q.space); err != nil {
			return nil, err
		}
		tag, err := q.tx.Exec(q, `delete from batches where id=$1 and account in(select id from accounts where space=$2)`, in.Batch, q.space)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() != 1 {
			return nil, invalid("Batch not found")
		}
		return ok, q.checkUnits()
	}
	a, err := q.account(in.Account)
	if err != nil {
		return nil, err
	}
	if len(in.Data) == 0 || len(in.Data) > 5<<20 {
		return nil, invalid("Select a statement up to 5 MiB")
	}
	hash := digest(string(in.Data))
	var exists bool
	if err = q.row(`select exists(select from batches where account=$1 and digest=$2)`, a.ID, hash).Scan(&exists); err != nil {
		return nil, err
	}
	if exists {
		return nil, invalid("File already imported for this account")
	}
	parsed, err := statement.Parse(q, in.Data, in.Options)
	if err != nil {
		return nil, invalid(err.Error())
	}
	if len(parsed.Rows) > 5000 {
		return nil, invalid("Split statements into at most 5000 rows")
	}
	existing, err := collect[struct {
		Date, Amount, Kind, Reference string
		Same                          bool
	}](q, `select booked::text,trim_scale(amount)::text,e.kind,reference,account=$1 from entries e join accounts a on a.id=account where space=$2 and currency=$3`, a.ID, q.space, a.Currency)
	if err != nil {
		return nil, err
	}
	refs := map[string]bool{}
	matches := map[string]bool{}
	other := map[string]bool{}
	for _, e := range existing {
		if e.Same {
			refs[e.Reference] = true
			matches[e.Date+":"+e.Amount+":"+e.Kind] = true
		} else {
			other[e.Date+":"+e.Amount] = true
		}
	}
	skipped := map[int]bool{}
	for _, i := range in.Skip {
		if i < 0 || i >= len(parsed.Rows) {
			return nil, invalid("Unknown row")
		}
		skipped[i] = true
	}
	rows := []previewRow{}
	issues := append([]string{}, parsed.Issues...)
	entries := []Entry{}
	refsToSave := []string{}
	var endDate, balance string
	change := decimal.Zero
	for i, row := range parsed.Rows {
		e := Entry{ID: newID(), Account: a.ID, Date: row.Date, Kind: row.Kind, Amount: row.Amount, Note: row.Note, Category: row.Category, Symbol: row.Symbol, Quantity: row.Quantity}
		ref := ""
		if row.Reference != "" {
			ref = parsed.Provider + ":" + row.Reference
		}
		conflict := ""
		if err := e.validate(a); err != nil {
			conflict = err.Error()
		} else if row.Currency != "" && row.Currency != a.Currency {
			conflict = "Wrong currency"
		} else if ref != "" && refs[ref] {
			conflict = "Duplicate provider ID"
		} else {
			amount := decimal.RequireFromString(e.Amount)
			key := row.Date + ":" + amount.String()
			if matches[key+":"+row.Kind] {
				conflict = "Possible duplicate: check before including"
			} else if other[key] {
				conflict = "Possible transfer: review the other account"
			}
			if !skipped[i] {
				if ref != "" {
					refs[ref] = true
				}
				matches[key+":"+row.Kind] = true
				entries = append(entries, e)
				refsToSave = append(refsToSave, ref)
				if row.Date >= endDate {
					endDate = row.Date
					balance = row.Balance
				}
				switch e.Kind {
				case "expense", "buy", "fee", "tax", "transfer-out":
					amount = amount.Neg()
				}
				change = change.Add(amount)
				for _, charge := range []struct{ kind, value string }{{"fee", row.Fee}, {"tax", row.Tax}} {
					if charge.value == "" {
						continue
					}
					entries = append(entries, Entry{ID: newID(), Account: a.ID, Date: e.Date, Kind: charge.kind, Amount: charge.value, Note: e.Note})
					refsToSave = append(refsToSave, "")
					change = change.Sub(decimal.RequireFromString(charge.value))
				}
			}
		}
		rows = append(rows, previewRow{row, conflict})
		if !skipped[i] && conflict != "" && !strings.HasPrefix(conflict, "Possible") {
			issues = append(issues, fmt.Sprintf("Row %d: %s (exclude or correct)", i+1, conflict))
		}
	}
	out := object{"provider": parsed.Provider, "rows": rows, "issues": issues, "headers": parsed.Headers, "currency": a.Currency, "destination": a.Name, "change": change}
	if numeric.MatchString(balance) && endDate != "" {
		var delta number
		if err := q.row(`select coalesce(sum(case when kind in ('expense','fee','tax','buy','transfer-out','adjust-down') then -amount else amount end),0) from entries where account=$1 and booked<=$2::text::date`, a.ID, endDate).Scan(&delta); err != nil {
			return nil, err
		}
		opening := a.Opening
		if a.Kind == "debt" {
			opening = opening.Neg()
		}
		out["difference"] = opening.Add(delta).Add(change).Sub(decimal.RequireFromString(balance))
	}
	preview := base64.RawURLEncoding.EncodeToString(digest(fmt.Sprintf("%s:%x:%v:%v:%v", a.ID, hash, in.Options, in.Skip, out)))
	if route == "POST /preview" {
		out["confirm"] = preview
		return out, nil
	}
	if preview != in.Confirm || len(issues) > 0 || len(entries) == 0 {
		return nil, invalid("Preview again and resolve all issues before confirming")
	}
	batch := newID()
	if err = q.exec(`insert into batches(id,account,digest,provider)values($1,$2,$3,$4)`, batch, a.ID, hash, parsed.Provider); err != nil {
		return nil, err
	}
	for i, e := range entries {
		if err = q.insert(e, nil, batch, refsToSave[i]); err != nil {
			return nil, err
		}
	}
	return object{"batch": batch, "count": len(entries)}, q.checkUnits()
}
