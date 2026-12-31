package wallet

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

var feedNotFound = errors.New("feed HTTP 404: not found")

func fetch(ctx context.Context, endpoint string) ([]byte, error) {
	client := http.Client{Timeout: 25 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if err != nil {
		return nil, errors.New("invalid feed configuration")
	}
	res, err := client.Do(r)
	if err != nil {
		return nil, errors.New("data provider unavailable; check network")
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil, feedNotFound
	}
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("feed HTTP %d; check subscription, symbol and quota", res.StatusCode)
	}
	return io.ReadAll(io.LimitReader(res.Body, 8<<20))
}
func ecb(data []byte, since string) ([]quote, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(z.File) != 1 {
		return nil, errors.New("unexpected ECB archive")
	}
	f, err := z.File[0].Open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(io.LimitReader(f, 16<<20))
	header, err := r.Read()
	if err != nil {
		return nil, err
	}
	var result []quote
	for {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if !validDate(row[0]) {
			return nil, errors.New("invalid ECB date")
		}
		if row[0] < since {
			break
		}
		for i, code := range header {
			if i == 0 || code == "" || row[i] == "N/A" || row[i] == "" {
				continue
			}
			if !positive(row[i]) {
				return nil, errors.New("invalid ECB rate")
			}
			rate := decimal.NewFromInt(1).DivRound(decimal.RequireFromString(row[i]), 18)
			result = append(result, quote{"", "FX:" + code, row[0], "EUR", "ECB", rate})
		}
	}
	return result, nil
}
func storeQuotes(ctx context.Context, db *pgxpool.Pool, quotes []quote) error {
	if len(quotes) == 0 {
		return nil
	}
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "create temp table feed(space text,symbol text,day text,price text,currency text,source text) on commit drop"); err != nil {
			return err
		}
		_, err := tx.CopyFrom(ctx, pgx.Identifier{"feed"}, []string{"space", "symbol", "day", "price", "currency", "source"}, pgx.CopyFromSlice(len(quotes), func(i int) ([]any, error) {
			p := quotes[i]
			return []any{p.Space, p.Symbol, p.Date, p.Price.String(), p.Currency, p.Source}, nil
		}))
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `insert into prices select nullif(space,'')::uuid,symbol,day::date,price::numeric,currency,source from feed on conflict(space,symbol,day,source) do update set price=excluded.price,currency=excluded.currency`)
		return err
	})
}
func refreshECB(ctx context.Context, db *pgxpool.Pool) error {
	var since string
	if err := db.QueryRow(ctx, `select coalesce((max(day)-7)::text,'1999-01-01') from prices where source='ECB'`).Scan(&since); err != nil {
		return err
	}
	buf, err := fetch(ctx, "https://www.ecb.europa.eu/stats/eurofxref/eurofxref-hist.zip")
	if err != nil {
		return err
	}
	observations, err := ecb(buf, since)
	if err != nil {
		return err
	}
	return storeQuotes(ctx, db, observations)
}
func market(ctx context.Context, db *pgxpool.Pool, path string) error {
	optional := path == ""
	if optional {
		path = "/run/secrets/eodhd_key"
	}
	key, err := os.ReadFile(path)
	if optional && errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return errors.New("cannot read quote API key file")
	}
	if len(bytes.TrimSpace(key)) == 0 {
		return errors.New("empty quote API key file")
	}
	rows, err := db.Query(ctx, "select space::text,symbol,currency,ticker from instruments order by ticker")
	if err != nil {
		return err
	}
	instruments, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct{ Space, Symbol, Currency, Ticker string }])
	if err != nil {
		return err
	}
	for _, i := range instruments {
		time.Sleep(time.Second)
		data, err := fetch(ctx, "https://eodhd.com/api/eod/"+i.Ticker+"?fmt=json&api_token="+url.QueryEscape(strings.TrimSpace(string(key))))
		if err != nil {
			if errors.Is(err, feedNotFound) {
				log.Print("EODHD symbol not found; check exchange mappings")
				continue
			}
			return err
		}
		var points []struct {
			Date  string
			Close json.Number
		}
		if json.Unmarshal(data, &points) != nil || len(points) == 0 {
			return errors.New("unexpected EODHD data; verify exchange and subscription")
		}
		var quotes []quote
		for _, p := range points {
			if !validDate(p.Date) || !positive(p.Close.String()) {
				return errors.New("invalid EODHD close")
			}
			quotes = append(quotes, quote{i.Space, i.Symbol, p.Date, i.Currency, "EODHD", decimal.RequireFromString(p.Close.String())})
		}
		if err = storeQuotes(ctx, db, quotes); err != nil {
			return err
		}
	}
	return nil
}
func Refresh(ctx context.Context, db *pgxpool.Pool) {
	if os.Getenv("OFFLINE") == "true" {
		return
	}
	for {
		if err := refreshECB(ctx, db); err != nil {
			log.Printf("ECB refresh: %v", err)
		}
		if err := market(ctx, db, os.Getenv("EODHD_KEY_FILE")); err != nil {
			log.Printf("market refresh: %v", err)
		}
		now := time.Now().UTC()
		next := time.Date(now.Year(), now.Month(), now.Day(), 22, 0, 0, 0, time.UTC)
		if !next.After(now) {
			next = next.Add(24 * time.Hour)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(next)):
		}
	}
}
