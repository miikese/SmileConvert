package app

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

var ErrCredits = errors.New("NO_CREDITS")

func (a *App) reserve(ctx context.Context, tx *sql.Tx, user, batch string, mock bool, matchingOnly ...bool) (string, string, error) {
	kind, sub := "free", ""
	mode := "real"
	if mock {
		kind = "demo"
		mode = "demo"
	} else if len(matchingOnly) > 0 && matchingOnly[0] {
		kind = "matching"
	} else {
		var subid string
		err := tx.QueryRowContext(ctx, a.Store.Q("SELECT id FROM subscriptions WHERE user_id=? AND status='ACTIVE' AND expires_at>? AND remaining>reserved ORDER BY expires_at LIMIT 1"), user, time.Now().Unix()).Scan(&subid)
		if err == nil {
			res, e := tx.ExecContext(ctx, a.Store.Q("UPDATE subscriptions SET reserved=reserved+1 WHERE id=? AND status='ACTIVE' AND expires_at>? AND remaining>reserved"), subid, time.Now().Unix())
			if e != nil {
				return "", "", e
			}
			n, _ := res.RowsAffected()
			if n == 1 {
				kind = "subscription"
				sub = subid
			}
		}
		if sub == "" {
			res, e := tx.ExecContext(ctx, a.Store.Q("UPDATE users SET real_reserved=real_reserved+1 WHERE id=? AND real_credits>real_reserved AND enabled=1"), user)
			if e != nil {
				return "", "", e
			}
			n, _ := res.RowsAffected()
			if n != 1 {
				return "", "", ErrCredits
			}
		}
	}
	_, err := tx.ExecContext(ctx, a.Store.Q("INSERT INTO credit_reservations(batch_id,user_id,kind,subscription_id,status,created_at) VALUES(?,?,?,?,'RESERVED',?)"), batch, user, kind, sub, Now())
	if err != nil {
		return "", "", err
	}
	amount := 1
	if mock || kind == "matching" {
		amount = 0
	}
	_, err = tx.ExecContext(ctx, a.Store.Q("INSERT INTO credit_ledger(id,user_id,batch_id,kind,mode,amount,created_at) VALUES(?,?,?,'reserve',?,?,?)"), ID(), user, batch, mode, amount, Now())
	return kind, sub, err
}
func (a *App) settle(ctx context.Context, tx *sql.Tx, user, batch string, success bool) error {
	var kind, sub, status string
	err := tx.QueryRowContext(ctx, a.Store.Q("SELECT kind,subscription_id,status FROM credit_reservations WHERE batch_id=?"), batch).Scan(&kind, &sub, &status)
	if err != nil {
		return err
	}
	if status != "RESERVED" {
		return nil
	}
	event, state, mode := "release", "RELEASED", "real"
	amount := 1
	if success {
		event = "debit"
		state = "DEBITED"
	}
	if kind == "matching" {
		amount = 0
	}
	if kind == "demo" {
		mode = "demo"
		amount = 0
	}
	res, err := tx.ExecContext(ctx, a.Store.Q("UPDATE credit_reservations SET status=? WHERE batch_id=? AND status='RESERVED'"), state, batch)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return nil
	}
	if kind == "free" {
		debit := 0
		if success {
			debit = 1
		}
		_, err = tx.ExecContext(ctx, a.Store.Q("UPDATE users SET real_reserved=real_reserved-1,real_credits=real_credits-? WHERE id=? AND real_reserved>0"), debit, user)
	} else if kind == "subscription" {
		debit := 0
		if success {
			debit = 1
		}
		_, err = tx.ExecContext(ctx, a.Store.Q("UPDATE subscriptions SET reserved=reserved-1,remaining=remaining-? WHERE id=? AND reserved>0"), debit, sub)
	}
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, a.Store.Q("INSERT INTO credit_ledger(id,user_id,batch_id,kind,mode,amount,created_at) VALUES(?,?,?,?,?,?,?) ON CONFLICT DO NOTHING"), ID(), user, batch, event, mode, amount, Now())
	if err == nil && success && kind != "demo" && kind != "matching" {
		var available int
		if kind == "free" {
			err = tx.QueryRowContext(ctx, a.Store.Q("SELECT real_credits-real_reserved FROM users WHERE id=?"), user).Scan(&available)
		} else {
			err = tx.QueryRowContext(ctx, a.Store.Q("SELECT remaining-reserved FROM subscriptions WHERE id=?"), sub).Scan(&available)
		}
		if err == nil && available == 0 {
			err = a.notifyOnce(ctx, tx, "allowance-exhausted:"+batch, user, "Conversion allowance exhausted", "Your successful live conversion used the last available allowance. Review your credits and subscription in My Account.")
		}
	}
	return err
}
