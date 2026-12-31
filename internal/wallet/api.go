package wallet

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/time/rate"
)

type object = map[string]any
type problem struct {
	status  int
	message string
}

func (p problem) Error() string { return p.message }
func invalid(s string) error    { return problem{400, s} }

var denied = problem{403, "Permission denied"}
var unauthorized = problem{401, "Please sign in or pair again"}
var uuid = regexp.MustCompile(`(?i)^[a-f0-9]{8}(-[a-f0-9]{4}){3}-[a-f0-9]{12}$`)
var ok = object{"ok": true}

type request struct {
	context.Context
	tx                                             pgx.Tx
	r                                              *http.Request
	user, username, kind, scope, space, role, zone string
	admin, details, private                        bool
	cookie                                         *http.Cookie
}

func (q *request) exec(sql string, args ...any) error {
	_, err := q.tx.Exec(q, sql, args...)
	return err
}
func (q *request) row(sql string, args ...any) pgx.Row { return q.tx.QueryRow(q, sql, args...) }
func collect[T any](q *request, sql string, args ...any) ([]T, error) {
	rows, err := q.tx.Query(q, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[T])
}
func (q *request) list(sql string, args ...any) ([]map[string]any, error) {
	rows, err := q.tx.Query(q, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToMap)
}
func (q *request) read(v any) error {
	d := json.NewDecoder(q.r.Body)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		return invalid("Invalid JSON or unsupported fields")
	}
	return nil
}
func fail(w http.ResponseWriter, err error) {
	var p problem
	var db *pgconn.PgError
	switch {
	case errors.As(err, &p):
	case errors.Is(err, pgx.ErrNoRows):
		p = problem{404, "Record not found"}
	case errors.As(err, &db) && (db.Code == "23505" || db.Code == "40001" || db.Code == "40P01"):
		p = problem{409, "Conflicting change or duplicate record. Refresh and check your data."}
	default:
		if db != nil {
			log.Printf("database error: %s %s", db.Code, db.ConstraintName)
		} else {
			log.Printf("request failed: %T", err)
		}
		p = problem{500, "Operation failed"}
	}
	w.WriteHeader(p.status)
	json.NewEncoder(w).Encode(object{"error": p.message})
}
func Handler(db *pgxpool.Pool) http.Handler {
	limiter := rate.NewLimiter(1, 12)
	slots := make(chan struct{}, 2)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != "GET" && r.Method != "POST" {
			fail(w, problem{405, "Use GET or POST"})
			return
		}
		if r.Method == "POST" && strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]) != "application/json" {
			fail(w, invalid("Expected application/json"))
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
		route := r.Method + " " + r.URL.Path
		public := route == "POST /login" || route == "POST /register" || route == "POST /pair" ||
			route == "POST /passkeys/login/begin" || route == "POST /passkeys/login/finish"
		if public {
			if !limiter.Allow() {
				fail(w, problem{429, "Try again later"})
				return
			}
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			default:
				fail(w, problem{429, "Try again later"})
				return
			}
		}
		q := &request{Context: r.Context(), r: r, space: r.URL.Query().Get("space")}
		var result any
		err := pgx.BeginTxFunc(q, db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
			q.tx = tx
			if !public {
				if err := q.authorize(route); err != nil {
					return err
				}
			}
			var err error
			result, err = q.dispatch(route)
			return err
		})
		if err != nil {
			fail(w, err)
			return
		}
		if q.cookie != nil {
			http.SetCookie(w, q.cookie)
		}
		if d, ok := result.(download); ok {
			w.Header().Set("Content-Type", d.contentType)
			w.Header().Set("Content-Disposition", `attachment; filename="`+d.name+`"`)
			w.Write(d.body)
			return
		}
		if err = json.NewEncoder(w).Encode(result); err != nil {
			log.Print("response interrupted")
		}
	})
}
func (q *request) authorize(route string) error {
	auth := q.r.Header.Get("Authorization")
	token, bearer := strings.CutPrefix(auth, "Bearer ")
	if !bearer {
		cookie, err := q.r.Cookie("__Host-wallet")
		if err != nil {
			return unauthorized
		}
		token = cookie.Value
	}
	err := q.row(`select person::text,username,admin,kind,coalesce(space::text,''),details from grants join users on users.id=person where digest=$1 and expires>now() and kind in ('web','mcp','device')`, digest(token)).Scan(&q.user, &q.username, &q.admin, &q.kind, &q.scope, &q.details)
	if errors.Is(err, pgx.ErrNoRows) {
		return unauthorized
	}
	if err != nil {
		return err
	}
	if bearer == (q.kind == "web") {
		return unauthorized
	}
	if q.kind == "mcp" {
		if q.space != q.scope || !(route == "GET /report" || route == "GET /transactions" && q.details) {
			return denied
		}
	}
	if q.kind == "device" {
		switch route {
		case "GET /me", "GET /report", "GET /transactions", "POST /transactions":
		default:
			return denied
		}
	}
	switch route {
	case "GET /me", "POST /spaces", "POST /logout", "POST /revoke", "POST /invite", "POST /code",
		"GET /passkeys", "POST /passkeys/register/begin", "POST /passkeys/register/finish", "POST /passkeys/delete":
		return nil
	}
	if route == "GET /report" && q.space == "personal" {
		q.zone = "Europe/Berlin"
		return nil
	}
	if !uuid.MatchString(q.space) {
		return invalid("Select a space")
	}
	err = q.row(`select role,private,zone from members join spaces on spaces.id=space where space=$1 and person=$2`, q.space, q.user).Scan(&q.role, &q.private, &q.zone)
	if errors.Is(err, pgx.ErrNoRows) {
		return denied
	}
	if err != nil {
		return err
	}
	if q.r.Method == "POST" {
		if q.role == "viewer" {
			return denied
		}
		// A concurrent mutation must retry rather than validate against stale shares or holdings.
		return q.exec("update spaces set name=name where id=$1", q.space)
	}
	return nil
}
func (q *request) dispatch(route string) (any, error) {
	switch route {
	case "POST /login", "POST /register", "POST /pair":
		return q.login(route)
	case "GET /me":
		return q.me()
	case "POST /logout", "POST /revoke", "POST /invite", "POST /code", "POST /mcp":
		return q.credentials(route)
	case "POST /spaces", "GET /members", "POST /members":
		return q.spaces(route)
	case "POST /accounts", "POST /splits", "POST /budgets", "POST /goals", "POST /prices", "POST /instruments":
		return q.configure(route)
	case "GET /report":
		return q.report()
	case "POST /news-keywords":
		return q.newsKeywords()
	case "GET /transactions", "POST /transactions", "POST /delete":
		return q.ledger(route)
	case "POST /preview", "POST /import", "POST /undo", "GET /batches":
		return q.imports(route)
	case "GET /export":
		return q.export()
	case "GET /passkeys", "POST /passkeys/register/begin", "POST /passkeys/register/finish", "POST /passkeys/delete",
		"POST /passkeys/login/begin", "POST /passkeys/login/finish":
		return q.passkeys(route)
	}
	return nil, problem{404, "Unknown endpoint"}
}
func today(zone string) string {
	loc, err := time.LoadLocation(zone)
	if err != nil {
		panic(err)
	}
	return time.Now().In(loc).Format(time.DateOnly)
}
