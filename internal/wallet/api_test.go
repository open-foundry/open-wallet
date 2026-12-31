package wallet

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"openwallet/migrations"
)

func TestHousehold(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL to run against a disposable PostgreSQL database")
	}
	ctx := t.Context()
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	schema := "test_" + strings.ReplaceAll(newID(), "-", "")
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(ctx, "create schema "+schema); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := db.Exec(context.Background(), "drop schema "+schema+" cascade"); err != nil {
			t.Error(err)
		}
	}()
	if err = migrations.Run(ctx, db); err != nil {
		t.Fatal(err)
	}
	code, err := Bootstrap(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	handler := Handler(db)
	var cookie *http.Cookie
	var token string
	origin := testOrigin
	send := func(path string, data any, status int) *httptest.ResponseRecorder {
		t.Helper()
		method := "GET"
		if data != nil {
			method = "POST"
		}
		buf, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(method, path, bytes.NewReader(buf))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		} else if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s got %d, expected %d: %s", path, w.Code, status, w.Body)
		}
		if list := w.Result().Cookies(); len(list) > 0 {
			cookie = list[0]
		}
		return w
	}
	call := func(path string, data any, status int) object {
		t.Helper()
		var out object
		if err := json.Unmarshal(send(path, data, status).Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	register := func(name, code string) {
		call("/register", object{"username": name, "password": newID(), "code": code}, 200)
	}
	register("alice", code)
	alice := cookie
	options := func(begin object) object { return begin["options"].(object)["publicKey"].(object) }
	laptop := newSoftKey(t)
	begin := call("/passkeys/register/begin", object{}, 200)
	creation := options(begin)
	if creation["rp"].(object)["id"] != "wallet.test" || creation["authenticatorSelection"].(object)["residentKey"] != "required" {
		t.Fatalf("passkey must be discoverable and bound to the browser's host: %v", creation)
	}
	call("/passkeys/register/finish", object{"token": begin["token"], "name": "Laptop", "credential": laptop.attest(t, creation)}, 200)
	call("/passkeys/register/finish", object{"token": begin["token"], "credential": laptop.attest(t, creation)}, 400)
	handle, err := b64.DecodeString(creation["user"].(object)["id"].(string))
	if err != nil {
		t.Fatal(err)
	}
	cookie = nil
	login := call("/passkeys/login/begin", object{}, 200)
	forged := laptop.assert(t, options(login), handle, 1)
	forged["response"].(object)["signature"] = laptop.assert(t, object{"rpId": "wallet.test", "challenge": "other"}, handle, 1)["response"].(object)["signature"]
	call("/passkeys/login/finish", object{"token": login["token"], "credential": forged}, 401)
	login = call("/passkeys/login/begin", object{}, 200)
	assertion := object{"token": login["token"], "credential": laptop.assert(t, options(login), handle, 1)}
	call("/passkeys/login/finish", assertion, 200)
	if call("/me", nil, 200)["username"] != "alice" {
		t.Fatal("passkey must sign in its owner")
	}
	cookie = nil
	call("/passkeys/login/finish", assertion, 400)
	origin = "https://evil.test"
	login = call("/passkeys/login/begin", object{}, 200)
	call("/passkeys/login/finish", object{"token": login["token"], "credential": laptop.assert(t, options(login), handle, 2)}, 401)
	origin = "http://wallet.test"
	call("/passkeys/login/begin", object{}, 400)
	origin = testOrigin
	cookie = alice
	var keys []object
	if err = json.Unmarshal(send("/passkeys", nil, 200).Body.Bytes(), &keys); err != nil || len(keys) != 1 || keys[0]["name"] != "Laptop" || keys[0]["used"] == nil {
		t.Fatalf("passkey list: %v %v", keys, err)
	}
	call("/passkeys/delete", object{"id": keys[0]["id"]}, 200)
	call("/passkeys/delete", object{"id": keys[0]["id"]}, 404)
	login = call("/passkeys/login/begin", object{}, 200)
	cookie = nil
	call("/passkeys/login/finish", object{"token": login["token"], "credential": laptop.assert(t, options(login), handle, 3)}, 401)
	cookie = alice
	// Fresh in-memory sign-in throttle for the rest of the scenario.
	handler = Handler(db)
	private := call("/me", nil, 200)["spaces"].([]any)[0].(object)["id"].(string)
	invite := call("/invite", object{}, 200)["code"].(string)
	register("bob", invite)
	bob := cookie
	call("/report?space="+private, nil, 403)
	cookie = alice
	shared := call("/spaces", object{"name": "Home"}, 200)["id"].(string)
	call("/members?space="+shared, object{"username": "bob", "role": "viewer"}, 200)
	date := "2025-01-01"
	add := func(space, kind, name, opening, own, other string) string {
		t.Helper()
		return call("/accounts?space="+space, object{"kind": kind, "name": name, "opening": opening, "date": date, "currency": "EUR", "shares": object{"alice": own, "bob": other}}, 200)["id"].(string)
	}
	cash := add(private, "cash", "Current", "10000", "100", "0")
	asset := add(shared, "asset", "Car", "5000", "40", "60")
	add(shared, "debt", "Loan", "2000", "50", "50")
	call("/splits?space="+shared, object{"account": asset, "date": "2025-02-01", "shares": object{"alice": "70", "bob": "20"}}, 400)
	call("/splits?space="+shared, object{"account": asset, "date": "2025-02-01", "shares": object{"alice": "70", "bob": "30"}}, 200)
	report := func(space, day string) object { return call("/report?space="+space+"&date="+day, nil, 200) }
	if report("personal", date)["worth"] != "11000.00" || report("personal", "2025-02-01")["worth"] != "12500.00" {
		t.Fatal("wrong dated ownership")
	}
	cookie = bob
	call("/goals?space="+shared, object{}, 403)
	cookie = alice
	broker := add(private, "brokerage", "Stocks", "0", "100", "0")
	post := func(path string, data any) object { t.Helper(); return call("/"+path+"?space="+private, data, 200) }
	post("budgets", object{"date": date, "category": "Rent", "limit": "2000"})
	post("goals", object{"name": "Travel", "target": "3000", "saved": "2000"})
	income := Entry{ID: newID(), Date: date, Account: cash, Kind: "income", Amount: "3000"}
	post("transactions", income)
	post("transactions", income)
	post("transactions", Entry{ID: newID(), Date: date, Account: cash, Kind: "expense", Category: "Rent", Amount: "1900"})
	post("transactions", Entry{ID: newID(), Date: date, Account: cash, Kind: "transfer", To: broker, Amount: "500", Received: "500"})
	post("transactions", Entry{ID: newID(), Date: date, Account: broker, Kind: "buy", Amount: "500", Quantity: "0.5", Symbol: "ETF"})
	if report(private, date)["incomplete"] != true {
		t.Fatal("missing quote silently ignored")
	}
	post("prices", object{"date": "2025-01-02", "symbol": "ETF", "price": "1400", "currency": "EUR"})
	r := report(private, "2025-01-02")
	if r["worth"] != "11300.00" || r["savings"] != "1100.00" || r["budgets"].([]any)[0].(object)["spent"] != "1900.00" {
		t.Fatalf("unexpected report: %v", r)
	}
	for _, item := range r["accounts"].([]any) {
		a := item.(object)
		if gain, has := a["gain"]; a["kind"] == "brokerage" && gain != "200.00" || a["kind"] == "cash" && has {
			t.Fatalf("gain must be value minus transfers in, investments only: %v", a)
		}
	}
	if report(private, date)["incomplete"] != true || len(report(private, "2025-02-01")["budgets"].([]any)) != 0 {
		t.Fatal("lookahead or budget rollover")
	}
	data := object{"account": cash, "data": []byte("date,amount,currency,note\n2025-01-01,-10,EUR,Bread\n2025-01-01,-10,EUR,Bread\n")}
	preview := post("preview", data)
	if report(private, date)["savings"] != "1100.00" {
		t.Fatal("preview mutated ledger")
	}
	call("/import?space="+private, data, 400)
	data["confirm"] = preview["confirm"]
	batch := post("import", data)
	call("/import?space="+private, data, 400)
	if report(private, date)["savings"] != "1080.00" {
		t.Fatal("identical rows lost")
	}
	post("undo", object{"batch": batch["batch"]})
	if report(private, date)["savings"] != "1100.00" {
		t.Fatal("undo mismatch")
	}
	trade := object{"account": broker, "data": []byte("date;status;reference;assetType;type;isin;shares;amount;fee;tax;currency\n2025-01-02;Executed;tx1;Security;Buy;ETF;0,1;-140;1;2;EUR\n")}
	trade["confirm"] = post("preview", trade)["confirm"]
	tradeBatch := post("import", trade)
	if r := report(private, "2025-01-02"); r["savings"] != "1097.00" || r["worth"] != "11297.00" {
		t.Fatalf("trade charges not separated: %v", r)
	}
	post("undo", object{"batch": tradeBatch["batch"]})
	post("news-keywords", object{"symbol": "ETF", "keywords": "Example Corp, MSCI World"})
	call("/news-keywords?space="+private, object{"symbol": "ETF"}, 400)
	if report(private, date)["news"].(object)["keywords"].(object)["ETF"] != "Example Corp, MSCI World" {
		t.Fatal("news keywords not saved")
	}
	cookie = bob
	call("/news-keywords?space="+shared, object{"symbol": "ETF", "keywords": "Test"}, 403)
	if w := send("/export?space="+shared+"&format=xlsx", nil, 200); !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal("viewer export is not a download")
	}
	call("/export?space="+private+"&format=csv", nil, 403)
	call("/export?space="+shared+"&format=pdf", nil, 400)
	if report("personal", date)["news"] != nil {
		t.Fatal("private topics leaked to another user")
	}
	cookie = alice
	token = post("mcp", object{})["code"].(string)
	if report(private, date)["news"] != nil {
		t.Fatal("MCP grant leaked portfolio news")
	}
	if _, leaked := report(private, date)["accounts"]; leaked {
		t.Fatal("summary leaked accounts")
	}
	call("/transactions?space="+private, nil, 403)
	call("/report?space="+shared, nil, 403)
	call("/goals?space="+private, object{}, 403)
	token = ""
	token = post("mcp", object{"details": true})["code"].(string)
	history := call("/transactions?space="+private, nil, 200)["transactions"].([]any)
	if len(history) != 5 {
		t.Fatal("unexpected history")
	}
	call("/export?space="+private+"&format=csv", nil, 403)
	token = ""
	body := send("/export?space="+private+"&format=csv", nil, 200).Body.Bytes()
	z, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatal(err)
	}
	f, err := z.Open("transactions.csv")
	if err != nil {
		t.Fatal(err)
	}
	if rows, err := csv.NewReader(f).ReadAll(); err != nil || len(rows) != len(history)+1 {
		t.Fatalf("export does not match ledger: %v %v", len(rows), err)
	}
	var exported bytes.Buffer
	if err = Export(ctx, db, &exported, private, "xlsx"); err != nil || exported.Len() == 0 {
		t.Fatal("CLI export failed", err)
	}
	if Export(ctx, db, &exported, newID(), "csv") == nil {
		t.Fatal("exported unknown space")
	}
	token = ""
	pair := call("/code", object{}, 200)
	token = call("/pair", pair, 200)["token"].(string)
	call("/pair", pair, 400)
	call("/me", nil, 200)
	call("/export?space="+private+"&format=csv", nil, 403)
	call("/invite", object{}, 403)
	old := token
	token = ""
	for _, item := range call("/me", nil, 200)["grants"].([]any) {
		grant := item.(object)
		call("/revoke", object{"id": grant["id"]}, 200)
	}
	token = old
	call("/me", nil, 401)
	token = ""
	usd := post("accounts", object{"kind": "cash", "name": "Dollars", "date": "2025-03-01", "currency": "USD", "opening": "0"})["id"].(string)
	post("transactions", Entry{ID: newID(), Date: "2025-03-01", Account: usd, Kind: "income", Amount: "100", Euro: "85"})
	post("prices", object{"date": "2025-03-01", "symbol": "FX:USD", "currency": "EUR", "price": "0.9"})
	if r := report(private, "2025-03-08"); r["worth"] != "11390.00" || r["savings"] != "85.00" || r["incomplete"] != false || len(r["warnings"].([]any)) < 2 {
		t.Fatalf("FX valuation vs cash flow: %v", r)
	}
	post("transactions", Entry{ID: newID(), Date: "2025-04-01", Account: broker, Kind: "units-in", Amount: "0", Quantity: "0.5", Symbol: "ETF"})
	post("prices", object{"date": "2025-04-01", "symbol": "ETF", "price": "700", "currency": "EUR"})
	if r := report(private, "2025-04-01"); r["worth"] != "11390.00" || r["savings"] != "0.00" {
		t.Fatalf("2 for 1 split changed wealth: %v", r)
	}
	call("/transactions?space="+private, Entry{ID: newID(), Date: "2025-04-01", Account: broker, Kind: "units-out", Amount: "0", Quantity: "1.1", Symbol: "ETF"}, 400)
	post("transactions", Entry{ID: newID(), Date: "2025-04-15", Account: broker, Kind: "units-out", Amount: "0", Quantity: "1", Symbol: "ETF"})
	if report(private, "2025-04-15")["news"] != nil {
		t.Fatal("closed position still contributes news")
	}
	post("transactions", Entry{ID: newID(), Date: "2025-04-16", Account: broker, Kind: "units-in", Amount: "0", Quantity: "1", Symbol: "ETF"})
	s, err := decodeBroker([]byte(exampleFeed), "p", time.Date(2025, 5, 2, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if storeBroker(ctx, db, cash, s) == nil {
		t.Fatal("accepted non-brokerage destination")
	}
	for range 2 {
		if err := storeBroker(ctx, db, broker, s); err != nil {
			t.Fatal(err)
		}
	}
	post("transactions", Entry{ID: newID(), Date: "2025-05-01", Account: broker, Kind: "dividend", Amount: "10"})
	if r := report(private, "2025-05-01"); r["worth"] != "10801.11" || r["savings"] != "10.00" {
		t.Fatalf("snapshot must replace ledger valuation without changing savings: %v", r)
	}
	topics := report(private, "2025-05-01")["news"].(object)["keywords"].(object)
	if _, exists := topics["ETF"]; exists || topics["DE000TEST123"] != "" {
		t.Fatalf("snapshot holdings must replace old topics: %v", topics)
	}
	if report(private, "2025-04-30")["worth"] != "11390.00" {
		t.Fatal("snapshot leaked into prior history")
	}
	if len(report(private, "2025-05-04")["warnings"].([]any)) < 2 {
		t.Fatal("missing stale snapshot warning")
	}
}
