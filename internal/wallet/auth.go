package wallet

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/argon2"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

func digest(s string) []byte { hash := sha256.Sum256([]byte(s)); return hash[:] }
func secret() string         { return base64.RawURLEncoding.EncodeToString(random(32)) }
func random(n int) []byte    { b := make([]byte, n); rand.Read(b); return b }
func hash(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, 3, 64*1024, 2, 32)
}
func Bootstrap(ctx context.Context, db *pgxpool.Pool) (string, error) {
	code := secret()
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `lock table grants in exclusive mode; delete from grants where kind='bootstrap'`); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `insert into grants(digest,kind,expires) select $1,'bootstrap',now()+interval '30 minutes' where not exists(select from users)`, digest(code))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errors.New("already initialized")
		}
		return nil
	})
	return code, err
}

var validName = regexp.MustCompile(`^[a-z0-9_.-]{2,48}$`)

func (q *request) login(route string) (any, error) {
	var in struct{ Username, Password, Code string }
	if err := q.read(&in); err != nil {
		return nil, err
	}
	name := strings.ToLower(strings.TrimSpace(in.Username))
	token := secret()
	if route == "POST /pair" {
		err := q.row(`delete from grants using users where digest=$1 and person=users.id and kind='pair' and expires>now() returning person::text,username`, digest(in.Code)).Scan(&q.user, &name)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, invalid("Pairing code expired or invalid")
		}
		if err != nil {
			return nil, err
		}
		return object{"username": name, "token": token}, q.issue(token, "device", 90*24*time.Hour, false)
	}
	if !validName.MatchString(name) || len(in.Password) < 12 || len(in.Password) > 256 {
		return nil, invalid("Use a 2-48 character username (letters, digits, . - _) and a 12-256 byte password")
	}
	if route == "POST /register" {
		var kind string
		err := q.row(`delete from grants where digest=$1 and expires>now() and kind in ('invite','bootstrap') returning kind`, digest(in.Code)).Scan(&kind)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, invalid("Invitation expired or invalid")
		}
		if err != nil {
			return nil, err
		}
		salt := random(16)
		if err = q.row(`insert into users(username,salt,hash,admin) values($1,$2,$3,$4) returning id::text`, name, salt, hash(in.Password, salt), kind == "bootstrap").Scan(&q.user); err != nil {
			return nil, err
		}
		if _, err = q.newSpace("Private", true, "Europe/Berlin"); err != nil {
			return nil, err
		}
	} else {
		var salt, want []byte
		err := q.row("select id::text,salt,hash from users where username=$1", name).Scan(&q.user, &salt, &want)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if subtle.ConstantTimeCompare(hash(in.Password, salt), want) != 1 {
			return nil, problem{401, "Incorrect username or password"}
		}
	}
	q.cookie = sessionCookie(token, 86400)
	return ok, q.issue(token, "web", 24*time.Hour, false)
}
func sessionCookie(token string, age int) *http.Cookie {
	return &http.Cookie{Name: "__Host-wallet", Value: token, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, Path: "/", MaxAge: age}
}
func (q *request) issue(token, kind string, ttl time.Duration, details bool) error {
	var space any
	if kind == "mcp" {
		space = q.space
	}
	return q.exec(`insert into grants(digest,person,kind,space,details,expires) values($1,$2,$3,$4,$5,$6)`, digest(token), q.user, kind, space, details, time.Now().Add(ttl))
}
func (q *request) credentials(route string) (any, error) {
	var in struct {
		ID      string
		Details bool
	}
	if err := q.read(&in); err != nil {
		return nil, err
	}
	code := secret()
	switch route {
	case "POST /logout":
		c, err := q.r.Cookie("__Host-wallet")
		if err != nil {
			return nil, err
		}
		q.cookie = sessionCookie("", -1)
		return ok, q.exec("delete from grants where digest=$1", digest(c.Value))
	case "POST /revoke":
		if !uuid.MatchString(in.ID) {
			return nil, invalid("Invalid grant")
		}
		return ok, q.exec(`delete from grants where person=$1 and id=$2`, q.user, in.ID)
	case "POST /invite":
		if !q.admin {
			return nil, denied
		}
		return object{"code": code}, q.issue(code, "invite", 24*time.Hour, false)
	case "POST /code":
		code = base64.RawURLEncoding.EncodeToString(random(12))
		return object{"code": code}, q.issue(code, "pair", 5*time.Minute, false)
	default:
		return object{"code": code}, q.issue(code, "mcp", 30*24*time.Hour, in.Details)
	}
}
func (q *request) me() (any, error) {
	spaces, err := q.list(`select space::text as id,name,role,private,zone from members join spaces on id=space where person=$1 order by private desc,name`, q.user)
	if err != nil {
		return nil, err
	}
	out := object{"username": q.username, "admin": q.admin, "spaces": spaces}
	if q.kind == "web" {
		out["source"] = os.Getenv("SOURCE_URL")
		out["grants"], err = q.list(`select id::text,kind,space::text,details,expires from grants where person=$1 and expires>now() and kind!='web' order by expires`, q.user)
	}
	return out, err
}
func (q *request) newSpace(name string, private bool, zone string) (string, error) {
	var id string
	if err := q.row(`insert into spaces(name,private,zone)values($1,$2,$3)returning id::text`, name, private, zone).Scan(&id); err != nil {
		return "", err
	}
	return id, q.exec("insert into members values($1,$2,'owner')", id, q.user)
}
func (q *request) spaces(route string) (any, error) {
	if route == "GET /members" {
		return q.list(`select username,role from members join users on person=id where space=$1 order by username`, q.space)
	}
	var in struct{ Name, Username, Role, Zone string }
	if err := q.read(&in); err != nil {
		return nil, err
	}
	if route == "POST /spaces" {
		if in.Zone == "" {
			in.Zone = "Europe/Berlin"
		}
		if _, err := time.LoadLocation(in.Zone); err != nil || strings.TrimSpace(in.Name) == "" || len(in.Name) > 80 {
			return nil, invalid("Enter a space name and valid time zone")
		}
		id, err := q.newSpace(in.Name, false, in.Zone)
		return object{"id": id}, err
	}
	if q.private || q.role != "owner" || in.Username == q.username {
		return nil, denied
	}
	var id string
	if err := q.row("select id::text from users where username=$1", in.Username).Scan(&id); err != nil {
		return nil, err
	}
	switch in.Role {
	case "remove":
		var active bool
		if err := q.row(`select exists(select from splits s join accounts a on a.id=s.account where a.space=$1 and person=$2 and (s.effective>current_date or s.effective=(select max(effective) from splits where account=a.id and effective<=current_date)))`, q.space, id).Scan(&active); err != nil {
			return nil, err
		}
		if active {
			return nil, invalid("Reassign current and future ownership before removal")
		}
		if err := q.exec("delete from grants where space=$1 and person=$2", q.space, id); err != nil {
			return nil, err
		}
		return ok, q.exec("delete from members where space=$1 and person=$2", q.space, id)
	case "owner", "editor", "viewer":
		return ok, q.exec("insert into members values($1,$2,$3) on conflict(space,person) do update set role=excluded.role", q.space, id, in.Role)
	}
	return nil, invalid("Invalid role")
}
