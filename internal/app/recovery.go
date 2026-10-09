package app

import (
	"context"
	"errors"
	"golang.org/x/crypto/bcrypt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type EmailMessage struct {
	To      string `json:"to"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
}
type EmailProvider interface {
	Deliver(context.Context, EmailMessage) error
}
type DisabledEmail struct{}

func (DisabledEmail) Deliver(context.Context, EmailMessage) error {
	return errors.New("EMAIL_UNAVAILABLE")
}

// DevelopmentMail writes operator-readable messages privately. It never sends an email.
type DevelopmentMail struct{ Directory string }

func (p DevelopmentMail) Deliver(ctx context.Context, msg EmailMessage) error {
	if err := os.MkdirAll(p.Directory, 0700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(p.Directory, ID()+".json"), []byte(JSON(msg)), 0600)
}
func (a *App) recoveryRequest(w http.ResponseWriter, r *http.Request) {
	if a.Config.Production || a.Config.DevelopmentEmailDir == "" {
		fail(w, 503, "RECOVERY_UNAVAILABLE", "Account recovery delivery is not configured. Contact the operator.")
		return
	}
	var in struct {
		Email string `json:"email"`
	}
	if !decode(w, r, &in) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if !a.Limiter.Allow("recovery:"+email, 3, time.Hour) {
		fail(w, 429, "RATE_LIMITED", "Please wait before requesting another reset.")
		return
	}
	var id string
	err := a.Store.Row(r.Context(), "SELECT id FROM users WHERE email=? AND enabled=1", email).Scan(&id)
	if err == nil {
		token := ID() + ID()
		_, err = a.Store.Exec(r.Context(), "INSERT INTO password_resets(token_hash,user_id,expires_at,used_at) VALUES(?,?,?,'')", Hash(token), id, time.Now().Add(20*time.Minute).Unix())
		if err == nil {
			err = (DevelopmentMail{a.Config.DevelopmentEmailDir}).Deliver(r.Context(), EmailMessage{To: email, Subject: "SmartConvert password reset — development mailbox", Body: a.Config.Origin + "/reset?token=" + token})
		}
		a.logError(err)
	}
	reply(w, 202, map[string]string{"message": "If the account is eligible, a development recovery message has been prepared for the local operator. No email has been sent."})
}
func (a *App) recoveryReset(w http.ResponseWriter, r *http.Request) {
	if a.Config.Production || a.Config.DevelopmentEmailDir == "" {
		fail(w, 503, "RECOVERY_UNAVAILABLE", "Account recovery delivery is not configured.")
		return
	}
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.Password) < 12 || len(in.Password) > 72 || len(in.Token) != 96 {
		fail(w, 422, "INVALID_RESET", "Use a valid reset link and a 12–72 byte password.")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), 12)
	if err != nil {
		fail(w, 422, "INVALID_RESET", "Check your password.")
		return
	}
	tx, err := a.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	defer tx.Rollback()
	var id string
	err = tx.QueryRowContext(r.Context(), a.Store.Q("SELECT user_id FROM password_resets WHERE token_hash=? AND expires_at>? AND used_at=''"), Hash(in.Token), time.Now().Unix()).Scan(&id)
	if err != nil {
		fail(w, 422, "INVALID_RESET", "Reset link is invalid or expired.")
		return
	}
	res, err := tx.ExecContext(r.Context(), a.Store.Q("UPDATE password_resets SET used_at=? WHERE token_hash=? AND used_at=''"), Now(), Hash(in.Token))
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		fail(w, 422, "INVALID_RESET", "Reset link has already been used.")
		return
	}
	_, err = tx.ExecContext(r.Context(), a.Store.Q("UPDATE users SET password_hash=? WHERE id=?"), string(hash), id)
	if err == nil {
		_, err = tx.ExecContext(r.Context(), a.Store.Q("DELETE FROM sessions WHERE user_id=?"), id)
	}
	if err != nil || tx.Commit() != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
