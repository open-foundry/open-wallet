package wallet

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/jackc/pgx/v5"
)

type passkeyUser struct {
	id, name    string
	credentials []webauthn.Credential
}

func (u *passkeyUser) WebAuthnID() []byte                         { return []byte(u.id) }
func (u *passkeyUser) WebAuthnName() string                       { return u.name }
func (u *passkeyUser) WebAuthnDisplayName() string                { return u.name }
func (u *passkeyUser) WebAuthnCredentials() []webauthn.Credential { return u.credentials }

var passkeyRejected = problem{401, "Passkey not accepted. Try again or sign in with your password."}

// The relying party follows the browser's origin, so any HTTPS address in front
// of the wallet works without configuration. Browsers only allow passkeys for
// the origin they are on, and plain HTTP is refused except on localhost.
func relyingParty(r *http.Request) (*webauthn.WebAuthn, error) {
	origin, err := url.Parse(r.Header.Get("Origin"))
	unusable := invalid("Passkeys need the wallet's HTTPS address")
	if err != nil || origin.Host == "" || origin.Path != "" || origin.User != nil {
		return nil, unusable
	}
	host := origin.Hostname()
	if origin.Scheme != "https" && !(origin.Scheme == "http" && host == "localhost") {
		return nil, unusable
	}
	rp, err := webauthn.New(&webauthn.Config{RPID: host, RPDisplayName: "Open Wallet", RPOrigins: []string{origin.Scheme + "://" + origin.Host}})
	if err != nil {
		return nil, unusable
	}
	return rp, nil
}

func (q *request) passkeyUser(id string) (*passkeyUser, error) {
	u := &passkeyUser{id: id}
	if err := q.row("select username from users where id=$1", id).Scan(&u.name); err != nil {
		return nil, err
	}
	rows, err := q.tx.Query(q, "select credential from passkeys where person=$1", id)
	if err != nil {
		return nil, err
	}
	u.credentials, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (webauthn.Credential, error) {
		var c webauthn.Credential
		return c, r.Scan(&c)
	})
	return u, err
}

func (q *request) ceremony(kind string, options any, session *webauthn.SessionData) (any, error) {
	token := secret()
	data, err := json.Marshal(session)
	if err != nil {
		return nil, err
	}
	if err = q.exec("delete from ceremonies where expires<now()"); err != nil {
		return nil, err
	}
	err = q.exec(`insert into ceremonies values($1,nullif($2,'')::uuid,$3,$4,$5)`, digest(token), q.user, kind, data, time.Now().Add(5*time.Minute))
	return object{"token": token, "options": options}, err
}

func (q *request) takeCeremony(token, kind string) (*webauthn.SessionData, error) {
	var session webauthn.SessionData
	err := q.row(`delete from ceremonies where digest=$1 and kind=$2 and expires>now() and person is not distinct from nullif($3,'')::uuid returning session`, digest(token), kind, q.user).Scan(&session)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, invalid("Passkey request expired. Try again.")
	}
	return &session, err
}

func rejected(err error) error {
	var p *protocol.Error
	if errors.As(err, &p) {
		log.Printf("passkey rejected: %s", p.Type)
	} else {
		log.Printf("passkey rejected: %T", err)
	}
	return passkeyRejected
}

func (q *request) passkeys(route string) (any, error) {
	if route == "GET /passkeys" {
		type stored struct {
			ID      []byte
			Name    string
			Created time.Time
			Used    *time.Time
		}
		list, err := collect[stored](q, "select id,name,created,used from passkeys where person=$1 order by created", q.user)
		out := make([]object, len(list))
		for i, p := range list {
			out[i] = object{"id": base64.RawURLEncoding.EncodeToString(p.ID), "name": p.Name, "created": p.Created, "used": p.Used}
		}
		return out, err
	}
	var in struct {
		Token, Name, ID string
		Credential      json.RawMessage
	}
	if err := q.read(&in); err != nil {
		return nil, err
	}
	if route == "POST /passkeys/delete" {
		id, err := base64.RawURLEncoding.DecodeString(in.ID)
		if err != nil {
			return nil, invalid("Invalid passkey")
		}
		tag, err := q.tx.Exec(q, "delete from passkeys where id=$1 and person=$2", id, q.user)
		if err == nil && tag.RowsAffected() == 0 {
			err = pgx.ErrNoRows
		}
		return ok, err
	}
	rp, err := relyingParty(q.r)
	if err != nil {
		return nil, err
	}
	switch route {
	case "POST /passkeys/register/begin":
		user, err := q.passkeyUser(q.user)
		if err != nil {
			return nil, err
		}
		if len(user.credentials) >= 20 {
			return nil, invalid("Remove a passkey before adding another")
		}
		exclude := make([]protocol.CredentialDescriptor, len(user.credentials))
		for i, c := range user.credentials {
			exclude[i] = c.Descriptor()
		}
		options, session, err := rp.BeginRegistration(user, webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired), webauthn.WithExclusions(exclude))
		if err != nil {
			return nil, err
		}
		return q.ceremony("register", options, session)
	case "POST /passkeys/register/finish":
		name := strings.TrimSpace(in.Name)
		if name == "" {
			name = "Passkey"
		}
		if len(name) > 60 {
			return nil, invalid("Use a passkey name of up to 60 bytes")
		}
		session, err := q.takeCeremony(in.Token, "register")
		if err != nil {
			return nil, err
		}
		parsed, err := protocol.ParseCredentialCreationResponseBytes(in.Credential)
		if err != nil {
			return nil, rejected(err)
		}
		user, err := q.passkeyUser(q.user)
		if err != nil {
			return nil, err
		}
		credential, err := rp.CreateCredential(user, *session, parsed)
		if err != nil {
			return nil, rejected(err)
		}
		return ok, q.exec("insert into passkeys(id,person,name,credential) values($1,$2,$3,$4)", credential.ID, q.user, name, credential)
	case "POST /passkeys/login/begin":
		options, session, err := rp.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
		if err != nil {
			return nil, err
		}
		return q.ceremony("login", options, session)
	default: // POST /passkeys/login/finish
		session, err := q.takeCeremony(in.Token, "login")
		if err != nil {
			return nil, err
		}
		parsed, err := protocol.ParseCredentialRequestResponseBytes(in.Credential)
		if err != nil {
			return nil, rejected(err)
		}
		var user *passkeyUser
		credential, err := rp.ValidateDiscoverableLogin(func(_, handle []byte) (webauthn.User, error) {
			if !uuid.MatchString(string(handle)) {
				return nil, errors.New("unknown user handle")
			}
			user, err = q.passkeyUser(string(handle))
			return user, err
		}, *session, parsed)
		if err != nil {
			return nil, rejected(err)
		}
		// A counter that went backwards suggests a copied authenticator.
		if credential.Authenticator.CloneWarning {
			return nil, rejected(errors.New("clone warning"))
		}
		if err = q.exec("update passkeys set credential=$1,used=now() where id=$2 and person=$3", credential, credential.ID, user.id); err != nil {
			return nil, err
		}
		q.user = user.id
		token := secret()
		q.cookie = sessionCookie(token, 86400)
		return ok, q.issue(token, "web", 24*time.Hour, false)
	}
}
