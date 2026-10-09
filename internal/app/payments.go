package app

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type Quote struct {
	Customer, Plan, Currency string
	Amount                   int64
	Kind                     string
	AutoRenew                bool
}
type PaymentProvider interface {
	Initialize(context.Context, Quote) (string, error)
	Verify(context.Context, string) (bool, error)
	Refund(context.Context, string) error
}
type DisabledProvider struct{}

func (DisabledProvider) Initialize(context.Context, Quote) (string, error) {
	return "", errors.New("PAYMENTS_DISABLED")
}
func (DisabledProvider) Verify(context.Context, string) (bool, error) {
	return false, errors.New("PAYMENTS_DISABLED")
}
func (DisabledProvider) Refund(context.Context, string) error { return errors.New("PAYMENTS_DISABLED") }

// TestProvider is a local contract stub. It does not process money or activate plans.
type TestProvider struct{ DisabledProvider }

func (TestProvider) Initialize(ctx context.Context, q Quote) (string, error) {
	if q.Amount < 0 || (q.Currency != "NGN" && q.Currency != "USD") {
		return "", errors.New("INVALID_QUOTE")
	}
	return "TEST-" + ID(), nil
}

type PaymentEvent struct {
	ID           string `json:"id"`
	Subscription string `json:"subscription_id"`
	Customer     string `json:"customer_id"`
	Plan         string `json:"plan_id"`
	Currency     string `json:"currency"`
	Amount       int64  `json:"amount"`
	Type         string `json:"type"`
	Occurred     int64  `json:"occurred_at"`
}

func signPayment(secret, timestamp string, body []byte) string {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte(timestamp + "."))
	h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}
func verifyPayment(secret, signature string, body []byte, now time.Time) bool {
	parts := strings.Split(signature, ",")
	if len(parts) != 2 || !strings.HasPrefix(parts[0], "t=") || !strings.HasPrefix(parts[1], "v1=") {
		return false
	}
	t := strings.TrimPrefix(parts[0], "t=")
	stamp, err := strconv.ParseInt(t, 10, 64)
	if err != nil || now.Unix()-stamp > 300 || stamp-now.Unix() > 300 {
		return false
	}
	return hmac.Equal([]byte(strings.TrimPrefix(parts[1], "v1=")), []byte(signPayment(secret, t, body)))
}
func (a *App) webhook(w http.ResponseWriter, r *http.Request) {
	if a.Config.Production || !a.Config.TestPayments || len(a.Config.PaymentSecret) < 32 {
		fail(w, 503, "PAYMENTS_DISABLED", "Real payment processing is not configured.")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 131072))
	if err != nil {
		fail(w, 413, "BODY_TOO_LARGE", "Event is too large.")
		return
	}
	if !verifyPayment(a.Config.PaymentSecret, r.Header.Get("X-Test-Signature"), body, time.Now()) {
		fail(w, 401, "INVALID_SIGNATURE", "Test signature is invalid or expired.")
		return
	}
	r.Body = io.NopCloser(strings.NewReader(string(body)))
	var in PaymentEvent
	if !decode(w, r, &in) {
		return
	}
	if in.ID == "" || len(in.ID) > 128 || in.Occurred <= 0 || in.Occurred > time.Now().Add(5*time.Minute).Unix() || !contains([]string{"paid", "failed", "refunded", "cancelled"}, in.Type) {
		fail(w, 422, "INVALID_EVENT", "Check the test event fields.")
		return
	}
	tx, err := a.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	defer tx.Rollback()
	if a.Store.Postgres {
		tx.ExecContext(r.Context(), "SELECT pg_advisory_xact_lock(20261012)")
	}
	var user, plan, currency, oldStatus string
	var amount int64
	err = tx.QueryRowContext(r.Context(), a.Store.Q("SELECT user_id,plan_id,currency,amount,status FROM subscriptions WHERE id=?"), in.Subscription).Scan(&user, &plan, &currency, &amount, &oldStatus)
	if err != nil || user != in.Customer || plan != in.Plan || currency != in.Currency || amount != in.Amount {
		fail(w, 422, "QUOTE_MISMATCH", "Event does not match the server-stored subscription quote.")
		return
	}
	var previous string
	err = tx.QueryRowContext(r.Context(), a.Store.Q("SELECT payload_hash FROM payment_events WHERE id=?"), in.ID).Scan(&previous)
	hash := Hash(string(body))
	if err == nil {
		if previous != hash {
			fail(w, 409, "EVENT_CONFLICT", "Event identifier already has a different payload.")
			return
		}
		reply(w, 200, map[string]string{"status": "duplicate", "provider": "test-only"})
		return
	}
	_, err = tx.ExecContext(r.Context(), a.Store.Q("INSERT INTO payment_events(id,provider,payload_hash,subscription_id,event_type,occurred_at,created_at) VALUES(?,'test-only',?,?,?,?,?)"), in.ID, hash, in.Subscription, in.Type, in.Occurred, Now())
	if err != nil {
		fail(w, 409, "EVENT_CONFLICT", "The event was already processed.")
		return
	}
	var latest int64
	tx.QueryRowContext(r.Context(), a.Store.Q("SELECT occurred_at FROM payment_state WHERE subscription_id=?"), in.Subscription).Scan(&latest)
	if in.Occurred > latest {
		status := map[string]string{"paid": "ACTIVE", "failed": "PENDING", "refunded": "CANCELLED", "cancelled": "CANCELLED"}[in.Type]
		if oldStatus == "ACTIVE" && in.Type == "failed" {
			status = "ACTIVE"
		}
		_, err = tx.ExecContext(r.Context(), a.Store.Q("UPDATE subscriptions SET status=? WHERE id=?"), status, in.Subscription)
		if err == nil {
			_, err = tx.ExecContext(r.Context(), a.Store.Q("INSERT INTO payment_state(subscription_id,occurred_at,event_id) VALUES(?,?,?) ON CONFLICT(subscription_id) DO UPDATE SET occurred_at=excluded.occurred_at,event_id=excluded.event_id"), in.Subscription, in.Occurred, in.ID)
		}
	}
	if err != nil || tx.Commit() != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	reply(w, 200, map[string]string{"status": "recorded", "provider": "test-only"})
}
