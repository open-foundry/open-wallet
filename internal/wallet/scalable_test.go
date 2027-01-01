package wallet

import (
	"encoding/json"
	"openwallet/integrations/scalable"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const exampleFeed = `{
 "fetched":"2025-05-01T14:00:00Z",
 "overview":{"ok":true,"data":{"account_id":"a","portfolio_id":"p","result":{
   "valuation":{"total":"123.45","securities":120,"crypto":3.45},
   "timestamps":{"valuation_timestamp_utc":"2025-05-01T13:30:00Z"}}}},
 "cash":{"ok":true,"data":{"account_id":"a","portfolio_id":"p","result":{"cash_balance":"-12.34","buying_power":999}}},
 "holdings":{"ok":true,"data":{"account_id":"a","portfolio_id":"p","result":{
   "count":1,"items":[{"isin":"DE000TEST123","name":"Test fund","quantity":0.125,"valuation":"120","valuation_currency":"EUR"}],
   "crypto_items":[{"ticker":"BTC","name":"Bitcoin","position":{"filled":"0.00003"}}]}}}
}`

func TestScalableSnapshot(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("HOME", dir)
	var sections map[string]json.RawMessage
	if err := json.Unmarshal([]byte(exampleFeed), &sections); err != nil {
		t.Fatal(err)
	}
	for command, key := range map[string]string{"overview": "overview", "cash-breakdown": "cash", "holdings": "holdings"} {
		if err := os.WriteFile(filepath.Join(dir, command), sections[key], 0600); err != nil {
			t.Fatal(err)
		}
	}
	const cli = `#!/bin/sh
test "$1" = broker && test "$3" = --portfolio-id && test "$4" = p && test "$5" = --json || exit 1
/bin/cat "$HOME/$2"
`
	if err := os.WriteFile(filepath.Join(dir, "sc"), []byte(cli), 0700); err != nil {
		t.Fatal(err)
	}
	data, err := scalable.Snapshot(t.Context(), "p")
	if err != nil {
		t.Fatal(err)
	}
	s, err := decodeBroker(data, "p", time.Now())
	if err != nil || s.Cash.String() != "-12.34" || len(s.Holdings) != 2 {
		t.Fatalf("invalid combined snapshot: %+v, %v", s, err)
	}
	if err := os.Remove(filepath.Join(dir, "cash-breakdown")); err != nil {
		t.Fatal(err)
	}
	if data, err := scalable.Snapshot(t.Context(), "p"); err == nil || data != nil {
		t.Fatal("accepted a partial snapshot after a failed CLI command")
	}
}

func TestScalableRead(t *testing.T) {
	now := time.Date(2025, 5, 1, 14, 1, 0, 0, time.UTC)
	s, err := decodeBroker([]byte(exampleFeed), "p", now)
	if err != nil {
		t.Fatal(err)
	}
	if s.Invested.Add(s.Cash).String() != "111.11" || len(s.Holdings) != 2 || s.Holdings[0].Units.String() != "0.125" || s.Holdings[1].Units.String() != "0.00003" {
		t.Fatal("incorrect cash or fractional positions")
	}
	for _, change := range [][2]string{
		{`"ok":true`, `"ok":false`},
		{`"portfolio_id":"p"`, `"portfolio_id":"other"`},
		{`"account_id":"a"`, `"account_id":"other"`},
		{`"cash_balance":"-12.34"`, `"cash_balance":null`},
		{`"total":"123.45"`, `"total":null`},
		{`"count":1`, `"count":2`},
		{`"quantity":0.125`, `"quantity":null`},
	} {
		data := strings.Replace(exampleFeed, change[0], change[1], 1)
		if _, err := decodeBroker([]byte(data), "p", now); err == nil {
			t.Errorf("accepted %s", change[1])
		}
	}
}
