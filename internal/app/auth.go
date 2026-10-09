package app

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/crypto/bcrypt"
	"io"
	"net/http"
	"net/mail"
	"strings"
	"time"
)

type User struct {
	ID       string `json:"id"`
	Email    string `json:"email"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	Enabled  bool   `json:"enabled"`
	Credits  int    `json:"real_credits"`
	Reserved int    `json:"reserved_credits"`
	Theme    string `json:"theme"`
	Region   string `json:"region"`
	CSRF     string `json:"csrf,omitempty"`
}
type key int

const userKey key = 1

func current(r *http.Request) *User { u, _ := r.Context().Value(userKey).(*User); return u }
func validEmail(email string) bool {
	m, err := mail.ParseAddress(email)
	return err == nil && m.Address == email && len(email) <= 254
}
func (a *App) CreateUser(ctx context.Context, email, name, password, role string) (string, error) {
	return a.createUser(ctx, email, name, password, role, 12)
}

// BootstrapOwner is available only to the local CLI. The public signup policy is unchanged.
func (a *App) BootstrapOwner(ctx context.Context, email, name, password string) (string, error) {
	return a.createUser(ctx, email, name, password, "SUPER_ADMIN", 8)
}
func (a *App) createUser(ctx context.Context, email, name, password, role string, minimum int) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	name = strings.TrimSpace(name)
	if !validEmail(email) || len(name) < 1 || len(name) > 100 || len(password) < minimum || len(password) > 72 {
		return "", errors.New("INVALID_ACCOUNT")
	}
	if role != "USER" && role != "ADMIN" && role != "SUPER_ADMIN" {
		return "", errors.New("INVALID_ROLE")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return "", err
	}
	tx, err := a.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var freeLimit int
	if err = tx.QueryRowContext(ctx, "SELECT free_limit FROM application_settings WHERE id=1").Scan(&freeLimit); err != nil {
		return "", err
	}
	id := ID()
	_, err = tx.ExecContext(ctx, a.Store.Q("INSERT INTO users(id,email,name,password_hash,role,real_credits,created_at) VALUES(?,?,?,?,?,?,?)"), id, email, name, string(hash), role, freeLimit, Now())
	if err != nil {
		return "", errors.New("ACCOUNT_UNAVAILABLE")
	}
	if role == "SUPER_ADMIN" {
		if _, err = tx.ExecContext(ctx, a.Store.Q("INSERT INTO bootstrap_guard(id,user_id) VALUES(1,?)"), id); err != nil {
			return "", errors.New("BOOTSTRAP_ALREADY_USED")
		}
	}
	_, err = tx.ExecContext(ctx, a.Store.Q("INSERT INTO credit_ledger(id,user_id,batch_id,kind,mode,amount,created_at) VALUES(?,?,?,'grant','real',?,?)"), ID(), id, "signup-"+id, freeLimit, Now())
	if err != nil {
		return "", err
	}
	_, err = tx.ExecContext(ctx, a.Store.Q("INSERT INTO notifications(id,user_id,title,body,created_at) VALUES(?,?,?,?,?)"), ID(), id, "Welcome to SmartConvert", fmt.Sprintf("You have %d free successful live conversion batches. Demo exports never use these credits.", freeLimit), Now())
	if err != nil {
		return "", err
	}
	return id, tx.Commit()
}
func (a *App) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("sc_session")
		if err == nil {
			var u User
			var enabled int
			err = a.Store.Row(r.Context(), "SELECT u.id,u.email,u.name,u.role,u.enabled,u.real_credits,u.real_reserved,u.theme,u.region,s.csrf FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=? AND s.expires_at>?", Hash(cookie.Value), time.Now().Unix()).Scan(&u.ID, &u.Email, &u.Name, &u.Role, &enabled, &u.Credits, &u.Reserved, &u.Theme, &u.Region, &u.CSRF)
			if err == nil && enabled == 1 {
				u.Enabled = true
				r = r.WithContext(context.WithValue(r.Context(), userKey, &u))
			}
		}
		if strings.HasPrefix(r.URL.Path, "/api/") && r.URL.Path != "/api/recovery/request" && r.URL.Path != "/api/recovery/reset" && r.URL.Path != "/api/register" && r.URL.Path != "/api/login" && r.URL.Path != "/api/public" && r.URL.Path != "/api/payment/webhook" {
			if current(r) == nil {
				fail(w, 401, "AUTH_REQUIRED", "Please sign in to continue.")
				return
			}
			if r.Method != "GET" && r.Method != "HEAD" {
				if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(current(r).CSRF)) != 1 {
					fail(w, 403, "CSRF_REQUIRED", "Refresh this page and try again.")
					return
				}
			}
		}
		if strings.HasPrefix(r.URL.Path, "/api/admin/") {
			u := current(r)
			if u == nil || (u.Role != "ADMIN" && u.Role != "SUPER_ADMIN") {
				fail(w, 403, "FORBIDDEN", "Administrator access required.")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
func (a *App) register(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Name     string `json:"name"`
		Password string `json:"password"`
		Age      bool   `json:"age_confirmed"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !in.Age {
		fail(w, 422, "AGE_REQUIRED", "You must confirm that you are 18 or older.")
		return
	}
	id, err := a.CreateUser(r.Context(), in.Email, in.Name, in.Password, "USER")
	if err != nil {
		fail(w, 422, "ACCOUNT_UNAVAILABLE", "Check your details or sign in to an existing account.")
		return
	}
	a.session(w, r, id)
}
func (a *App) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if !a.Limiter.Allow("login:"+email, 5, time.Minute) {
		fail(w, 429, "RATE_LIMITED", "Please wait before trying again.")
		return
	}
	var id, hash string
	var enabled int
	err := a.Store.Row(r.Context(), "SELECT id,password_hash,enabled FROM users WHERE email=?", email).Scan(&id, &hash, &enabled)
	if errors.Is(err, sql.ErrNoRows) {
		hash = a.dummyHash
	}
	valid := bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Password)) == nil
	if err != nil || !valid || enabled != 1 {
		fail(w, 401, "INVALID_LOGIN", "Email or password is incorrect.")
		return
	}
	a.session(w, r, id)
}
func (a *App) session(w http.ResponseWriter, r *http.Request, id string) {
	token, csrf := ID(), ID()
	_, err := a.Store.Exec(r.Context(), "INSERT INTO sessions(token_hash,user_id,csrf,expires_at) VALUES(?,?,?,?)", Hash(token), id, csrf, time.Now().Add(24*time.Hour).Unix())
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "sc_session", Value: token, Path: "/", HttpOnly: true, Secure: a.Config.Production, SameSite: http.SameSiteLaxMode, MaxAge: 86400})
	reply(w, 200, map[string]any{"id": id, "csrf": csrf})
}
func (a *App) logout(w http.ResponseWriter, r *http.Request) {
	c, _ := r.Cookie("sc_session")
	if c != nil {
		a.Store.Exec(r.Context(), "DELETE FROM sessions WHERE token_hash=?", Hash(c.Value))
	}
	http.SetCookie(w, &http.Cookie{Name: "sc_session", Path: "/", MaxAge: -1, HttpOnly: true, Secure: a.Config.Production, SameSite: http.SameSiteLaxMode})
	reply(w, 200, map[string]bool{"ok": true})
}
func (a *App) account(w http.ResponseWriter, r *http.Request) {
	u := current(r)
	subs := []map[string]any{}
	rows, err := a.Store.Rows(r.Context(), "SELECT id,plan_id,currency,amount,status,remaining,expires_at FROM subscriptions WHERE user_id=? ORDER BY created_at DESC", u.ID)
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id, plan, currency, status string
		var amount, expiry int64
		var remaining int
		rows.Scan(&id, &plan, &currency, &amount, &status, &remaining, &expiry)
		if expiry < time.Now().Unix() && status == "ACTIVE" {
			status = "EXPIRED"
		}
		subs = append(subs, map[string]any{"id": id, "plan": plan, "currency": currency, "amount": amount, "status": status, "remaining": remaining, "expires_at": expiry})
	}
	reply(w, 200, map[string]any{"user": u, "subscriptions": subs, "checkout_enabled": false})
}
func (a *App) settings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name   string `json:"name"`
		Theme  string `json:"theme"`
		Region string `json:"region"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(strings.TrimSpace(in.Name)) < 1 || len(in.Name) > 100 || (in.Theme != "light" && in.Theme != "dark" && in.Theme != "system") || len(in.Region) < 2 || len(in.Region) > 10 {
		fail(w, 422, "INVALID_SETTINGS", "Check your settings.")
		return
	}
	_, err := a.Store.Exec(r.Context(), "UPDATE users SET name=?,theme=?,region=? WHERE id=?", strings.TrimSpace(in.Name), in.Theme, in.Region, current(r).ID)
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 131072))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		fail(w, 400, "INVALID_REQUEST", "Check the request fields.")
		return false
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		fail(w, 400, "INVALID_REQUEST", "Send one JSON object.")
		return false
	}
	return true
}
