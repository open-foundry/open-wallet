package wallet

import (
	"fmt"
	"github.com/shopspring/decimal"
	"sort"
	"time"
)

type posting struct {
	Account, Date, Kind, Category, Symbol string
	Amount, Quantity, Euro                number
}
type share struct {
	Account, Date string
	Percent       number
}
type quote struct {
	Space, Symbol, Date, Currency, Source string
	Price                                 number
}
type book struct {
	accounts  []account
	entries   map[string][]posting
	shares    map[string][]share
	prices    map[string][]quote
	snapshots map[string][]brokerSnapshot
	personal  bool
}

func (q *request) load(date string) (book, error) {
	b := book{personal: q.space == "personal", entries: map[string][]posting{}, shares: map[string][]share{}, prices: map[string][]quote{}}
	spaces, err := collect[struct{ ID string }](q, `select space::text from members where person=$1 and ($2='personal' or space::text=$2)`, q.user, q.space)
	if err != nil {
		return b, err
	}
	ids := []string{}
	for _, s := range spaces {
		ids = append(ids, s.ID)
	}
	b.accounts, err = collect[account](q, accountSQL+` where space=any($1::uuid[]) and opened<=$2::text::date order by name`, ids, date)
	if err != nil {
		return b, err
	}
	postings, err := collect[posting](q, `select account::text,booked::text,e.kind,category,symbol,amount,quantity,coalesce(euro,0) from entries e join accounts a on a.id=account where space=any($1::uuid[]) and booked<=$2::text::date`, ids, date)
	if err != nil {
		return b, err
	}
	for _, p := range postings {
		b.entries[p.Account] = append(b.entries[p.Account], p)
	}
	if b.personal {
		shares, err := collect[share](q, `select account::text,effective::text,sum(case when person=$1 then percent else 0 end) from splits join accounts a on a.id=account where space=any($2::uuid[]) group by account,effective order by effective desc`, q.user, ids)
		if err != nil {
			return b, err
		}
		for _, s := range shares {
			b.shares[s.Account] = append(b.shares[s.Account], s)
		}
	}
	prices, err := collect[quote](q, `with needed as (
 select 'FX:'||currency symbol from accounts where space=any($1::uuid[])
 union select 'FX:'||currency from prices where space=any($1::uuid[])
 union select symbol from entries join accounts on accounts.id=account where space=any($1::uuid[])
 ) select coalesce(space::text,''),symbol,day::text,currency,source,price from prices where symbol in(select symbol from needed) and (space is null or space=any($1::uuid[])) and day<=$2::text::date order by day desc,(source='manual') desc`, ids, date)
	if err != nil {
		return b, err
	}
	for _, p := range prices {
		b.prices[p.Symbol] = append(b.prices[p.Symbol], p)
	}
	snapshots, err := collect[brokerSnapshot](q, `select account::text,day::text,fetched,valuation_time,invested,cash,holdings
		from scalable_snapshots join accounts a on a.id=account
		where a.space=any($1::uuid[]) and day<=$2::text::date order by day desc`, ids, date)
	if err != nil {
		return b, err
	}
	b.snapshots = map[string][]brokerSnapshot{}
	for _, s := range snapshots {
		b.snapshots[s.Account] = append(b.snapshots[s.Account], s)
	}
	return b, nil
}
func (b book) fraction(id, date string) number {
	if !b.personal {
		return decimal.NewFromInt(1)
	}
	for _, s := range b.shares[id] {
		if s.Date <= date {
			return s.Percent.Shift(-2)
		}
	}
	return decimal.Zero
}

type snapshot struct {
	holdings                map[heldSymbol]string
	worth, income, expenses number
	spent                   map[string]number
	warnings                map[string]bool
	accounts                []object
	missing                 bool
}

func (b book) at(date string) snapshot {
	s := snapshot{spent: map[string]number{}, warnings: map[string]bool{}, accounts: []object{}, holdings: map[heldSymbol]string{}}
	for _, a := range b.accounts {
		if date < a.Opened {
			continue
		}
		fraction := b.fraction(a.ID, date)
		cash := a.Opening
		if a.Kind == "debt" {
			cash = cash.Neg()
		}
		// Money put in from outside; the rest of an investment's value is gain or loss.
		contributed := cash
		units := map[string]number{}
		observed := map[string]object{}
		lookup := func(symbol, day string) (number, string) {
			for _, p := range b.prices[symbol] {
				if p.Date > day || p.Space != "" && p.Space != a.Space {
					continue
				}
				then, _ := time.Parse(time.DateOnly, p.Date)
				asof, _ := time.Parse(time.DateOnly, day)
				age := int(asof.Sub(then).Hours() / 24)
				if age > 4 {
					s.warnings[fmt.Sprintf("%s: stale %s (%s, %s)", a.Name, symbol, p.Date, p.Source)] = true
				}
				if day == date {
					observed[symbol] = object{"date": p.Date, "source": p.Source, "age": age, "price": p.Price, "currency": p.Currency}
				}
				return p.Price, p.Currency
			}
			s.missing = true
			s.warnings[a.Name+": missing "+symbol+" on "+day] = true
			return decimal.Zero, "EUR"
		}
		eur := func(v number, currency, day string) number {
			if v.IsZero() || currency == "EUR" {
				return v
			}
			rate, _ := lookup("FX:"+currency, day)
			return v.Mul(rate)
		}
		for _, p := range b.entries[a.ID] {
			if p.Date > date {
				continue
			}
			v := p.Amount
			switch p.Kind {
			case "expense", "fee", "tax", "buy", "transfer-out", "adjust-down":
				v = v.Neg()
			}
			cash = cash.Add(v)
			if p.Kind == "transfer-in" || p.Kind == "transfer-out" {
				contributed = contributed.Add(v)
			}
			if p.Symbol != "" {
				qty := p.Quantity
				if p.Kind == "sell" || p.Kind == "units-out" {
					qty = qty.Neg()
				}
				units[p.Symbol] = units[p.Symbol].Add(qty)
			}
			if p.Date[:7] != date[:7] {
				continue
			}
			switch p.Kind {
			case "income", "interest", "dividend", "expense", "fee", "tax":
				f := b.fraction(a.ID, p.Date)
				value := p.Euro.Mul(f)
				if p.Euro.IsZero() {
					value = eur(p.Amount.Mul(f), a.Currency, p.Date)
				}
				if v.IsNegative() {
					s.expenses = s.expenses.Add(value)
					s.spent[p.Category] = s.spent[p.Category].Add(value)
				} else {
					s.income = s.income.Add(value)
				}
			}
		}
		if fraction.IsZero() {
			continue
		}
		// Ledger entries still drive savings. A snapshot replaces, rather than
		// augments, the account's cash and securities for net worth.
		if broker := b.brokerAt(a.ID, date); broker != nil {
			for _, h := range broker.Holdings {
				if h.Units.IsPositive() {
					s.holdings[heldSymbol{a.Space, h.Symbol}] = h.Name
				}
			}
			row, value := broker.report(a, fraction, date, s.warnings)
			row["gain"] = value.Sub(eur(contributed, a.Currency, date).Mul(fraction)).StringFixed(2)
			s.worth = s.worth.Add(value)
			s.accounts = append(s.accounts, row)
			continue
		}
		value := eur(cash, a.Currency, date)
		for symbol, qty := range units {
			if qty.IsZero() {
				continue
			}
			id := heldSymbol{a.Space, symbol}
			if _, named := s.holdings[id]; qty.IsPositive() && !named {
				s.holdings[id] = ""
			}
			price, currency := lookup(symbol, date)
			value = value.Add(eur(price.Mul(qty), currency, date))
		}
		value = value.Mul(fraction)
		s.worth = s.worth.Add(value)
		row := object{"id": a.ID, "name": a.Name, "currency": a.Currency, "kind": a.Kind, "balance": cash, "units": units, "quotes": observed, "share": fraction.Shift(2), "value": value.StringFixed(2)}
		if a.Kind == "brokerage" || a.Kind == "asset" {
			row["gain"] = value.Sub(eur(contributed, a.Currency, date).Mul(fraction)).StringFixed(2)
		}
		s.accounts = append(s.accounts, row)
	}
	return s
}
func (q *request) report() (any, error) {
	date := q.r.URL.Query().Get("date")
	if date == "" {
		date = today(q.zone)
	}
	if !validDate(date) {
		return nil, invalid("Use YYYY-MM-DD")
	}
	b, err := q.load(date)
	if err != nil {
		return nil, err
	}
	s := b.at(date)
	warnings := []string{}
	for warning := range s.warnings {
		warnings = append(warnings, warning)
	}
	sort.Strings(warnings)
	trend := []object{}
	month, _ := time.Parse(time.DateOnly, date[:7]+"-01")
	for i := 4; i >= 0; i-- {
		d := month.AddDate(0, -i, -1).Format(time.DateOnly)
		past := b.at(d)
		trend = append(trend, object{"date": d, "worth": past.worth.StringFixed(2), "incomplete": past.missing, "stale": len(past.warnings) > 0})
	}
	trend = append(trend, object{"date": date, "worth": s.worth.StringFixed(2), "incomplete": s.missing, "stale": len(s.warnings) > 0})
	budgets, goals := []object{}, []object{}
	if !b.personal {
		budgets, err = q.list(`select category,amount::text as "limit" from budgets where space=$1 and month=$2::text::date order by category`, q.space, date[:7]+"-01")
		if err != nil {
			return nil, err
		}
		for _, item := range budgets {
			item["spent"] = s.spent[item["category"].(string)].StringFixed(2)
		}
		goals, err = q.list(`select name,target::text,saved::text,due::text from goals where space=$1 order by name`, q.space)
		if err != nil {
			return nil, err
		}
	}
	result := object{"date": date, "incomplete": s.missing, "warnings": warnings, "trend": trend, "income": s.income.StringFixed(2), "expenses": s.expenses.StringFixed(2), "savings": s.income.Sub(s.expenses).StringFixed(2), "worth": s.worth.StringFixed(2), "accounts": s.accounts, "budgets": budgets, "goals": goals}
	if q.kind == "mcp" {
		delete(result, "accounts")
		if len(warnings) > 0 {
			result["warnings"] = []string{"Stale or missing valuations. Check dashboard."}
		}
	} else if len(s.holdings) > 0 {
		news, err := q.portfolioNews(s.holdings)
		if err != nil {
			return nil, err
		}
		result["news"] = news
	}
	return result, nil
}
