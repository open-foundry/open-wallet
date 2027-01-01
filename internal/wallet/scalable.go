package wallet

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"openwallet/integrations/scalable"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

type brokerResult[T any] struct {
	OK   bool `json:"ok"`
	Data struct {
		Portfolio string `json:"portfolio_id"`
		Account   string `json:"account_id"`
		Result    T      `json:"result"`
	} `json:"data"`
}

type brokerFeed struct {
	Fetched  time.Time
	Overview brokerResult[struct {
		Valuation  struct{ Total, Securities, Crypto *number }
		Timestamps struct {
			Valued *time.Time `json:"valuation_timestamp_utc"`
		}
	}]
	Cash brokerResult[struct {
		Balance *number `json:"cash_balance"`
	}]
	Holdings brokerResult[struct {
		Count *int
		Items []struct {
			ISIN, Name          string
			Quantity, Valuation *number
			Currency            string `json:"valuation_currency"`
			Outdated            bool   `json:"quote_is_outdated"`
		}
		Crypto []struct {
			Ticker, Name string
			Position     struct{ Filled *number }
		} `json:"crypto_items"`
	}]
}

type brokerHolding struct {
	Symbol   string  `json:"symbol"`
	Name     string  `json:"name"`
	Units    number  `json:"units"`
	Value    *number `json:"value"`
	Currency string  `json:"currency"`
	Outdated bool    `json:"outdated"`
}

type brokerSnapshot struct {
	Account, Date  string
	Fetched        time.Time
	Valued         *time.Time
	Invested, Cash number
	Holdings       []brokerHolding
}

func decodeBroker(data []byte, portfolio string, now time.Time) (brokerSnapshot, error) {
	var feed brokerFeed
	var s brokerSnapshot
	if json.Unmarshal(data, &feed) != nil || !feed.Overview.OK || !feed.Cash.OK || !feed.Holdings.OK {
		return s, errors.New("incomplete Scalable CLI response; check CLI version and login")
	}
	overview, cash, positions := feed.Overview.Data, feed.Cash.Data, feed.Holdings.Data
	if portfolio == "" || overview.Portfolio != portfolio || cash.Portfolio != portfolio || positions.Portfolio != portfolio ||
		overview.Account == "" || overview.Account != cash.Account || overview.Account != positions.Account {
		return s, errors.New("Scalable portfolio or account mismatch")
	}
	if feed.Fetched.IsZero() || feed.Fetched.After(now.Add(time.Minute)) {
		return s, errors.New("invalid Scalable snapshot time")
	}
	v := overview.Result.Valuation
	if v.Total == nil || cash.Result.Balance == nil || positions.Result.Items == nil || positions.Result.Count == nil || *positions.Result.Count != len(positions.Result.Items) {
		return s, errors.New("Scalable valuation, cash or holdings unavailable; retaining last snapshot")
	}
	s.Fetched, s.Valued = feed.Fetched, overview.Result.Timestamps.Valued
	s.Invested, s.Cash = *v.Total, *cash.Result.Balance
	// The broker overview is the invested portfolio. Never add individual
	// security values or buying power to that total.
	if v.Securities != nil && v.Crypto != nil {
		components := v.Securities.Add(*v.Crypto)
		if !components.Round(2).Equal(s.Invested.Round(2)) {
			if !components.Add(s.Cash).Round(2).Equal(s.Invested.Round(2)) {
				return s, errors.New("Scalable overview components do not reconcile")
			}
			s.Invested = components
		}
	}
	s.Holdings = []brokerHolding{}
	for _, p := range positions.Result.Items {
		if !symbolName.MatchString(p.ISIN) || p.Quantity == nil || p.Valuation != nil && !validCurrency(p.Currency) {
			return s, errors.New("invalid Scalable security position")
		}
		s.Holdings = append(s.Holdings, brokerHolding{p.ISIN, p.Name, *p.Quantity, p.Valuation, p.Currency, p.Outdated})
	}
	for _, p := range positions.Result.Crypto {
		if !symbolName.MatchString(p.Ticker) || p.Position.Filled == nil {
			return s, errors.New("invalid Scalable crypto position")
		}
		s.Holdings = append(s.Holdings, brokerHolding{Symbol: p.Ticker, Name: p.Name, Units: *p.Position.Filled})
	}
	return s, nil
}

func storeBroker(ctx context.Context, db *pgxpool.Pool, accountID string, s brokerSnapshot) error {
	tag, err := db.Exec(ctx, `insert into scalable_snapshots(account,day,fetched,valuation_time,invested,cash,holdings)
		select a.id,($2::timestamptz at time zone sp.zone)::date,$2,$3,$4,$5,$6
		from accounts a join spaces sp on sp.id=a.space
		where a.id=$1 and a.kind='brokerage' and a.currency='EUR'
		and a.opened<=($2::timestamptz at time zone sp.zone)::date
		on conflict(account,day) do update set fetched=excluded.fetched,valuation_time=excluded.valuation_time,
			invested=excluded.invested,cash=excluded.cash,holdings=excluded.holdings
		where scalable_snapshots.fetched<=excluded.fetched`, accountID, s.Fetched, s.Valued, s.Invested, s.Cash, s.Holdings)
	if err != nil {
		return errors.New("cannot store Scalable snapshot; check database and space time zone")
	}
	if tag.RowsAffected() != 1 {
		return errors.New("Scalable target must be an existing EUR brokerage account and snapshot must not be older than today's stored value")
	}
	return nil
}

func SyncScalable(ctx context.Context, db *pgxpool.Pool) {
	accountID, portfolio := os.Getenv("SCALABLE_ACCOUNT_ID"), os.Getenv("SCALABLE_PORTFOLIO_ID")
	if os.Getenv("OFFLINE") == "true" || accountID == "" && portfolio == "" {
		return
	}
	if !uuid.MatchString(accountID) || portfolio == "" {
		log.Print("Set SCALABLE_ACCOUNT_ID and SCALABLE_PORTFOLIO_ID to enable sync")
		return
	}
	ticker := time.NewTicker(6 * time.Hour)
	defer ticker.Stop()
	for {
		data, err := scalable.Snapshot(ctx, portfolio)
		if err != nil {
			log.Print(err)
		} else if s, err := decodeBroker(data, portfolio, time.Now()); err != nil {
			log.Print(err)
		} else if err := storeBroker(ctx, db, accountID, s); err != nil {
			log.Print(err)
		} else {
			log.Print("Scalable snapshot stored")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (b book) brokerAt(id, date string) *brokerSnapshot {
	for _, s := range b.snapshots[id] {
		if s.Date <= date {
			return &s
		}
	}
	return nil
}

func (s brokerSnapshot) report(a account, fraction decimal.Decimal, date string, warnings map[string]bool) (object, number) {
	asOf, _ := time.Parse(time.DateOnly, date)
	fetched, _ := time.Parse(time.DateOnly, s.Date)
	if asOf.Sub(fetched) > 24*time.Hour {
		warnings[a.Name+": last Scalable sync "+s.Date+"; check CLI login"] = true
	}
	if s.Valued != nil && asOf.Sub(*s.Valued) > 4*24*time.Hour {
		warnings[a.Name+": stale Scalable valuation"] = true
	}
	units := map[string]number{}
	for _, p := range s.Holdings {
		units[p.Symbol] = p.Units
		if p.Outdated {
			warnings[a.Name+": stale Scalable quote for "+p.Symbol] = true
		}
	}
	value := s.Invested.Add(s.Cash).Mul(fraction)
	return object{"id": a.ID, "name": a.Name, "currency": a.Currency, "kind": a.Kind, "balance": s.Cash, "units": units, "quotes": object{}, "share": fraction.Shift(2), "value": value.StringFixed(2),
		"scalable": object{"fetched": s.Fetched, "valued": s.Valued, "invested": s.Invested, "holdings": s.Holdings}}, value
}
