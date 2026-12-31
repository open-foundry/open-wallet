package wallet

import (
	"crypto/rand"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
	"golang.org/x/text/currency"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type number = decimal.Decimal

var numeric = regexp.MustCompile(`^-?[0-9]{1,18}(\.[0-9]{1,12})?$`)
var symbolName = regexp.MustCompile(`^[A-Z0-9][A-Z0-9._-]{0,39}$`)

func positive(s string) bool {
	if !numeric.MatchString(s) {
		return false
	}
	return decimal.RequireFromString(s).IsPositive()
}
func validCurrency(s string) bool {
	c, err := currency.ParseISO(s)
	return err == nil && c.String() == s && s != "XXX"
}
func validDate(s string) bool {
	t, err := time.Parse(time.DateOnly, s)
	return err == nil && t.Year() > 0
}
func newID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&15 | 64
	b[8] = b[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

type settings struct {
	Name, Kind, Currency, Date, Opening, Account, Category, Limit, Target, Saved, Due, Symbol, Price, Ticker string
	Shares                                                                                                   map[string]string
}

func (q *request) configure(route string) (any, error) {
	var s settings
	if err := q.read(&s); err != nil {
		return nil, err
	}
	s.Name = strings.TrimSpace(s.Name)
	s.Category = strings.TrimSpace(s.Category)
	if len(s.Name) > 100 || len(s.Category) > 100 {
		return nil, invalid("Name or category too long")
	}
	if route != "POST /goals" && route != "POST /instruments" && !validDate(s.Date) {
		return nil, invalid("Enter a valid date")
	}
	switch route {
	case "POST /accounts":
		if !q.private && q.role != "owner" {
			return nil, denied
		}
		switch s.Kind {
		case "cash", "debt", "brokerage", "asset":
		default:
			return nil, invalid("Unknown account type")
		}
		if s.Name == "" || !validCurrency(s.Currency) || !numeric.MatchString(s.Opening) || s.Kind == "debt" && strings.HasPrefix(s.Opening, "-") {
			return nil, invalid("Check account name, currency and opening amount. Enter debts as positive amounts.")
		}
		if err := q.row(`insert into accounts(space,name,kind,currency,opened,opening)values($1,$2,$3,$4,$5::text::date,$6::text::numeric)returning id::text`, q.space, s.Name, s.Kind, s.Currency, s.Date, s.Opening).Scan(&s.Account); err != nil {
			return nil, err
		}
		if q.private {
			s.Shares = map[string]string{q.username: "100"}
		}
		return object{"id": s.Account}, q.split(s)
	case "POST /splits":
		if q.private || q.role != "owner" {
			return nil, denied
		}
		return ok, q.split(s)
	case "POST /budgets":
		if s.Category == "" || !positive(s.Limit) {
			return nil, invalid("Enter a category and positive limit")
		}
		return ok, q.exec(`insert into budgets values($1,$2::text::date,$3,$4::text::numeric) on conflict(space,month,category) do update set amount=excluded.amount`, q.space, s.Date[:7]+"-01", s.Category, s.Limit)
	case "POST /goals":
		if s.Name == "" || !positive(s.Target) || !(positive(s.Saved) || s.Saved == "0") || s.Due != "" && !validDate(s.Due) {
			return nil, invalid("Invalid goal name, amount or deadline")
		}
		return ok, q.exec(`insert into goals values($1,$2,$3::text::numeric,$4::text::numeric,nullif($5,'')::date) on conflict(space,name) do update set target=excluded.target,saved=excluded.saved,due=excluded.due`, q.space, s.Name, s.Target, s.Saved, s.Due)
	case "POST /prices":
		if !(symbolName.MatchString(s.Symbol) || strings.HasPrefix(s.Symbol, "FX:") && validCurrency(s.Symbol[3:]) && s.Symbol != "FX:EUR" && s.Currency == "EUR") || !positive(s.Price) || !validCurrency(s.Currency) {
			return nil, invalid("Check symbol, positive price and currency. FX:USD means EUR per USD.")
		}
		return ok, q.exec(`insert into prices values($1,$2,$3::text::date,$4::text::numeric,$5,'manual') on conflict(space,symbol,day,source) do update set price=excluded.price,currency=excluded.currency`, q.space, s.Symbol, s.Date, s.Price, s.Currency)
	default:
		if !symbolName.MatchString(s.Symbol) || !symbolName.MatchString(s.Ticker) || !validCurrency(s.Currency) {
			return nil, invalid("Enter an instrument, exchange ticker and quote currency")
		}
		return ok, q.exec(`insert into instruments values($1,$2,$3,$4) on conflict(space,symbol) do update set ticker=excluded.ticker,currency=excluded.currency`, q.space, s.Symbol, s.Ticker, s.Currency)
	}
}
func (q *request) split(s settings) error {
	if !uuid.MatchString(s.Account) {
		return invalid("Choose an account")
	}
	var opened string
	if err := q.row("select opened::text from accounts where space=$1 and id=$2", q.space, s.Account).Scan(&opened); err != nil {
		return err
	}
	if s.Date < opened {
		return invalid("Ownership predates this account")
	}
	if err := q.exec("delete from splits where account=$1 and effective=$2::text::date", s.Account, s.Date); err != nil {
		return err
	}
	total := decimal.Zero
	for username, value := range s.Shares {
		if value == "0" {
			continue
		}
		if !positive(value) {
			return invalid("Invalid percentage")
		}
		total = total.Add(decimal.RequireFromString(value))
		tag, err := q.tx.Exec(q, `insert into splits select $1,$2::text::date,person,$3::text::numeric from members join users on id=person where username=$4 and space=$5`, s.Account, s.Date, value, username, q.space)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return invalid("Unknown member")
		}
	}
	if !total.Equal(decimal.NewFromInt(100)) {
		return invalid("Ownership must add up to 100%")
	}
	return nil
}

type Entry struct {
	ID       string `json:"id"`
	Account  string `json:"account"`
	Date     string `json:"date"`
	Kind     string `json:"kind"`
	Amount   string `json:"amount"`
	Category string `json:"category"`
	Note     string `json:"note"`
	Symbol   string `json:"symbol"`
	Quantity string `json:"quantity"`
	Euro     string `json:"euro"`
	To       string `json:"to"`
	Received string `json:"received"`
}
type account struct {
	ID, Space, Name, Kind, Currency, Opened string
	Opening                                 number
}

const accountSQL = `select id::text,space::text,name,kind,currency,opened::text,opening from accounts`

func (q *request) account(id string) (account, error) {
	if !uuid.MatchString(id) {
		return account{}, invalid("Select an account")
	}
	rows, err := q.tx.Query(q, accountSQL+" where id=$1 and space=$2", id, q.space)
	if err != nil {
		return account{}, err
	}
	return pgx.CollectOneRow(rows, pgx.RowToStructByPos[account])
}
func (e Entry) validate(a account) error {
	validAmount := positive(e.Amount)
	if e.Kind == "units-in" || e.Kind == "units-out" {
		validAmount = e.Amount == "0" && e.Euro == ""
	}
	if !validDate(e.Date) || e.Date < a.Opened || !validAmount || len(e.Note) > 500 || len(e.Category) > 100 || e.Euro != "" && (!positive(e.Euro) || a.Currency == "EUR") {
		return invalid("Check booking date, positive amount, optional EUR equivalent and description")
	}
	switch e.Kind {
	case "buy", "sell", "units-in", "units-out":
		if !symbolName.MatchString(e.Symbol) || !positive(e.Quantity) || a.Kind != "brokerage" {
			return invalid("Trades require a brokerage account, symbol and positive units")
		}
	case "income", "expense", "dividend", "interest", "fee", "tax", "transfer-in", "transfer-out", "adjust-up", "adjust-down":
		if e.Symbol != "" || e.Quantity != "" {
			return invalid("Only trades can have units")
		}
	default:
		return invalid("Unknown entry type")
	}
	return nil
}
func (q *request) insert(e Entry, transfer, batch any, ref string) error {
	return q.exec(`insert into entries values($1,$2,$3::text::date,$4,$5::text::numeric,$6,$7,$8,coalesce(nullif($9,'')::numeric,0),nullif($10,'')::numeric,$11,$12,$13)`, e.ID, e.Account, e.Date, e.Kind, e.Amount, e.Category, e.Note, e.Symbol, e.Quantity, e.Euro, transfer, batch, ref)
}
func (q *request) checkUnits() error {
	var negative bool
	err := q.row(`select exists(select from (select sum(case when e.kind in ('buy','units-in') then quantity else -quantity end)over(partition by account,symbol order by booked) units from entries e join accounts a on a.id=e.account where space=$1 and symbol<>'') t where units<0)`, q.space).Scan(&negative)
	if err != nil {
		return err
	}
	if negative {
		return invalid("Sale exceeds units held on that date")
	}
	return nil
}
func (q *request) ledger(route string) (any, error) {
	if route == "GET /transactions" {
		offset := 0
		if raw := q.r.URL.Query().Get("offset"); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil || v < 0 || v > 1000000 {
				return nil, invalid("Invalid offset")
			}
			offset = v
		}
		rows, err := q.list(`select e.id::text,account::text,booked::text as date,e.kind,amount::text,category,note,symbol,quantity::text,currency,batch::text from entries e join accounts a on a.id=account where space=$1 order by booked desc,e.id limit 50 offset $2`, q.space, offset)
		return object{"transactions": rows}, err
	}
	var e Entry
	if err := q.read(&e); err != nil {
		return nil, err
	}
	e.ID = strings.ToLower(e.ID)
	e.Account = strings.ToLower(e.Account)
	e.To = strings.ToLower(e.To)
	if !uuid.MatchString(e.ID) {
		return nil, invalid("Supply a transaction UUID")
	}
	if route == "POST /delete" {
		tag, err := q.tx.Exec(q, `delete from entries where (id=$1 or transfer=$1) and batch is null and account in(select id from accounts where space=$2) and (transfer is null or transfer=$1)`, e.ID, q.space)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 0 {
			return nil, invalid("Undo an import batch or delete the outgoing transfer instead")
		}
		return ok, q.checkUnits()
	}
	a, err := q.account(e.Account)
	if err != nil {
		return nil, err
	}
	var link any
	if e.Kind == "transfer" {
		if e.To == e.Account {
			return nil, invalid("Choose a different destination")
		}
		e.Kind = "transfer-out"
		link = e.ID
	} else if e.To != "" || e.Received != "" {
		return nil, invalid("Destination only applies to transfers")
	}
	if err = e.validate(a); err != nil {
		return nil, err
	}
	var old Entry
	err = q.row(`select e.id::text,e.account::text,e.booked::text,e.kind,e.amount::text,e.category,e.note,e.symbol,coalesce(nullif(e.quantity,0)::text,''),coalesce(e.euro::text,''),coalesce(t.account::text,''),coalesce(t.amount::text,'') from entries e left join entries t on t.transfer=e.id and t.id<>e.id where e.id=$1 and e.account=$2`, e.ID, e.Account).Scan(&old.ID, &old.Account, &old.Date, &old.Kind, &old.Amount, &old.Category, &old.Note, &old.Symbol, &old.Quantity, &old.Euro, &old.To, &old.Received)
	if err == nil {
		if old == e {
			return ok, nil
		}
		return nil, problem{409, "Transaction ID already used"}
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if err = q.insert(e, link, nil, ""); err != nil {
		return nil, err
	}
	if link != nil {
		b, err := q.account(e.To)
		if err != nil {
			return nil, err
		}
		if a.Currency == b.Currency && (!positive(e.Received) || !decimal.RequireFromString(e.Received).Equal(decimal.RequireFromString(e.Amount))) {
			return nil, invalid("Same-currency amounts must match")
		}
		dest := Entry{ID: newID(), Account: e.To, Date: e.Date, Kind: "transfer-in", Amount: e.Received, Note: e.Note}
		if err = dest.validate(b); err != nil {
			return nil, err
		}
		return ok, q.insert(dest, link, nil, "")
	}
	if e.Symbol != "" {
		return ok, q.checkUnits()
	}
	return ok, nil
}
