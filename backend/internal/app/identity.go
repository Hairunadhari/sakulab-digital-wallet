package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/argon2"

	"sakulab/internal/config"
	d "sakulab/internal/domain"
	"sakulab/internal/ports"
)

type Service struct {
	DB ports.Database
	C  config.Config
}
type Profile struct {
	ID     string `json:"id"`
	Handle string `json:"handle"`
	Role   string `json:"role"`
}
type Auth struct {
	Access  string  `json:"access_token"`
	Type    string  `json:"token_type"`
	TTL     int     `json:"expires_in"`
	User    Profile `json:"user"`
	Refresh string  `json:"-"`
	CSRF    string  `json:"-"`
}
type Registration struct {
	Email    string `json:"email"`
	Handle   string `json:"handle"`
	Password string `json:"password"`
	Pin      string `json:"pin"`
}
type Actor struct {
	Profile
	SID string
}

func id() string { return uuid.NewString() }

func digest(
	s string,
) string {
	x := sha256.Sum256([]byte(s))
	return hex.EncodeToString(x[:])
}

func Equal(
	a, b string,
) bool {
	return a != "" && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func random(
	n int,
) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

var hashing = make(chan struct{}, 3)

func derive(raw, salt string) string {
	hashing <- struct{}{}
	defer func() { <-hashing }()
	return salt + hex.EncodeToString(
		argon2.IDKey([]byte(raw), []byte(salt), 2, 19456, 1, 32),
	)
}

func hash(raw string) string { return derive(raw, random(16)) }
func verify(raw, encoded string) bool {
	return len(encoded) == 96 && Equal(encoded, derive(raw, encoded[:32]))
}

func (s *Service) Register(
	ctx context.Context,
	in Registration,
	operator bool,
) (Profile, error) {
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	a, e := mail.ParseAddress(in.Email)
	if e != nil || a.Address != in.Email || len(in.Email) > 254 ||
		!d.Handle.MatchString(in.Handle) ||
		utf8.RuneCountInString(in.Password) < 12 ||
		utf8.RuneCountInString(in.Password) > 128 {
		return Profile{}, d.Invalid
	}
	u := Profile{id(), in.Handle, "CUSTOMER"}
	pin := ""
	if operator {
		u.Role = "OPERATOR"
	} else {
		if !d.PIN.MatchString(in.Pin) || in.Handle == "operator" || in.Email == "operator@sakulab.test" {
			return Profile{}, d.Invalid
		}
		pin = hash(in.Pin + s.C.Pepper)
	}
	password := hash(in.Password)
	e = s.DB.Write(ctx, func(t ports.Tx) error {
		if er := t.Exec(`INSERT INTO users(id, handle, email, role, password_hash, pin_hash)
VALUES(?, ?, ?, ?, ?, ?)`, u.ID, u.Handle, in.Email, u.Role, password, pin); er != nil {
			return er
		}
		if operator {
			return nil
		}
		return t.Exec(
			"INSERT INTO accounts(id,user_id,kind) VALUES(?,?,'CUSTOMER')",
			id(),
			u.ID,
		)
	})
	if s.DB.IsDuplicate(e) {
		return u, d.Fail(409, "IDENTITY_TAKEN", "Email atau nama pengguna sudah terdaftar.")
	}
	return u, e
}

func (s *Service) issue(t ports.Tx, u Profile, family string) (Auth, error) {
	sid := id()
	raw := random(32)
	now := time.Now()
	a := Auth{Type: "Bearer", TTL: 600, Refresh: raw, CSRF: digest("csrf:" + raw), User: u}
	if e := t.Exec(`INSERT INTO sessions(id, user_id, family_id, refresh_hash, expires_at)
VALUES(?, ?, ?, ?, UTC_TIMESTAMP(6)+INTERVAL 7 DAY)`, sid, u.ID, family, digest(raw)); e != nil {
		return a, e
	}
	claims := jwt.RegisteredClaims{
		ID:        sid,
		Issuer:    "sakulab",
		Audience:  jwt.ClaimStrings{"wallet"},
		Subject:   u.ID,
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(10 * time.Minute)),
	}
	var e error
	a.Access, e = jwt.NewWithClaims(jwt.SigningMethodHS256, claims).
		SignedString([]byte(s.C.JWT))
	return a, e
}

func (s *Service) Login(ctx context.Context, email, password string) (Auth, error) {
	var u struct {
		Profile
		Password string `db:"password_hash"`
	}
	e := s.DB.GetContext(
		ctx,
		&u,
		"SELECT id,role,handle,password_hash FROM users WHERE email=?",
		strings.ToLower(strings.TrimSpace(email)),
	)
	if errors.Is(e, sql.ErrNoRows) {
		_ = hash("unavailable")
		return Auth{}, d.Unauthenticated
	}
	if e != nil {
		return Auth{}, e
	}
	if !verify(password, u.Password) {
		return Auth{}, d.Unauthenticated
	}
	var a Auth
	e = s.DB.Write(
		ctx,
		func(t ports.Tx) error { var err error; a, err = s.issue(t, u.Profile, id()); return err },
	)
	return a, e
}

func (s *Service) Rotate(
	ctx context.Context,
	raw, csrf string,
	logout bool,
) (Auth, error) {
	if raw == "" {
		return Auth{}, d.Unauthenticated
	}
	if !Equal(digest("csrf:"+raw), csrf) {
		return Auth{}, d.Forbidden
	}
	var a Auth
	var replay bool
	e := s.DB.Write(ctx, func(t ports.Tx) error {
		var r struct {
			Profile
			Family string
			Active int
		}
		err := t.Get(&r, `SELECT u.id, u.handle, u.role, s.family_id family, (s.revoked_at IS
NULL AND s.expires_at>UTC_TIMESTAMP(6)) active FROM sessions s JOIN
users u ON u.id=s.user_id WHERE refresh_hash=? FOR UPDATE`, digest(raw))
		if errors.Is(err, sql.ErrNoRows) {
			return d.Unauthenticated
		}
		if err != nil {
			return err
		}
		replay = r.Active != 1
		if err = t.Exec(`UPDATE sessions SET revoked_at=UTC_TIMESTAMP(6) WHERE family_id=? AND
revoked_at IS NULL`, r.Family); err != nil {
			return err
		}
		if replay || logout {
			return nil
		}
		a, err = s.issue(t, r.Profile, r.Family)
		return err
	})
	if e == nil && replay {
		return a, d.Unauthenticated
	}
	return a, e
}

func (s *Service) Authorize(ctx context.Context, token string) (Actor, error) {
	var c jwt.RegisteredClaims
	_, e := jwt.ParseWithClaims(
		token,
		&c,
		func(*jwt.Token) (any, error) { return []byte(s.C.JWT), nil },
		jwt.WithValidMethods([]string{"HS256"}),
		jwt.WithIssuer("sakulab"),
		jwt.WithAudience("wallet"),
		jwt.WithExpirationRequired(),
	)
	if e != nil {
		return Actor{}, d.Unauthenticated
	}
	var a Actor
	a.SID = c.ID
	e = s.DB.GetContext(
		ctx,
		&a.Profile,
		`SELECT u.id, u.handle, u.role FROM users u JOIN sessions s ON
s.user_id=u.id WHERE u.id=? AND s.id=? AND revoked_at IS NULL AND
expires_at>UTC_TIMESTAMP(6)`,
		c.Subject,
		c.ID,
	)
	if errors.Is(e, sql.ErrNoRows) {
		return a, d.Unauthenticated
	}
	return a, e
}

// Failed attempts must survive a subsequent financial rollback.
func (s *Service) verifyPIN(ctx context.Context, u string, pin string) error {
	if !d.PIN.MatchString(pin) {
		return d.Invalid
	}
	var h string
	if e := s.DB.GetContext(ctx, &h, "SELECT pin_hash FROM users WHERE id=?", u); e != nil {
		return e
	}
	good := verify(pin+s.C.Pepper, h)
	var denial error
	e := s.DB.Write(ctx, func(t ports.Tx) error {
		var r struct{ Attempts, Locked int }
		if e := t.Get(&r, `SELECT failed_pin_attempts attempts,
IFNULL(locked_until>UTC_TIMESTAMP(6), 0) locked FROM users WHERE id=?
FOR UPDATE`, u); e != nil {
			return e
		}
		if r.Locked != 0 {
			return d.Limited
		}
		if good {
			return t.Exec(
				`UPDATE users SET failed_pin_attempts=0, locked_until=NULL WHERE id=?`,
				u,
			)
		}
		denial = d.Fail(403, "INVALID_PIN", "PIN salah. Periksa kembali.")
		if r.Attempts >= 4 {
			denial = d.Limited
			return t.Exec(`UPDATE users SET failed_pin_attempts=0,
locked_until=UTC_TIMESTAMP(6)+INTERVAL 15 MINUTE WHERE id=?`, u)
		}
		return t.Exec(
			`UPDATE users SET failed_pin_attempts=failed_pin_attempts+1 WHERE id=?`,
			u,
		)
	})
	if e != nil {
		return e
	}
	return denial
}
