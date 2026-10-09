package app

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Inserts the deduplication claim and both delivery records atomically.
func (a *App) notifyOnce(ctx context.Context, tx *sql.Tx, key, user, title, body string) error {
	id := ID()
	// Locking the deduplication key is unnecessary: a unique constraint arbitrates concurrent schedulers.
	var prior string
	err := tx.QueryRowContext(ctx, a.Store.Q("SELECT notification_id FROM notification_events WHERE event_key=?"), key).Scan(&prior)
	if err == nil {
		return nil
	}
	if err != sql.ErrNoRows {
		return err
	}
	if _, err = tx.ExecContext(ctx, a.Store.Q("INSERT INTO notifications(id,user_id,title,body,created_at) VALUES(?,?,?,?,?)"), id, user, title, body, Now()); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, a.Store.Q("INSERT INTO notification_events(event_key,notification_id) VALUES(?,?) ON CONFLICT DO NOTHING"), key, id)
	if err != nil {
		return err
	}
	count, _ := res.RowsAffected()
	if count == 0 {
		_, err = tx.ExecContext(ctx, a.Store.Q("DELETE FROM notifications WHERE id=?"), id)
		return err
	}
	_, err = tx.ExecContext(ctx, a.Store.Q("INSERT INTO outbox(id,user_id,channel,payload,status,created_at) VALUES(?,?,'IN_APP',?,'DELIVERED',?)"), id, user, JSON(map[string]string{"title": title, "body": body}), Now())
	return err
}
func (a *App) runReminders(ctx context.Context, now time.Time) error {
	settings, err := a.systemSettings(ctx)
	if err != nil {
		return err
	}
	type subscription struct {
		id, user string
		expires  int64
	}
	rows, err := a.Store.Rows(ctx, "SELECT s.id,s.user_id,s.expires_at FROM subscriptions s JOIN users u ON u.id=s.user_id WHERE s.status='ACTIVE' AND u.enabled=1")
	if err != nil {
		return err
	}
	items := []subscription{}
	for rows.Next() {
		var s subscription
		if err = rows.Scan(&s.id, &s.user, &s.expires); err != nil {
			rows.Close()
			return err
		}
		items = append(items, s)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, s := range items {
		event, title, body := "", "", ""
		remaining := s.expires - now.Unix()
		if remaining <= 0 {
			event = "expired"
			title = "Subscription expired"
			body = "Your subscription has expired. Free credits remain available if your account has any."
		} else if settings.RemindersEnabled {
			threshold := 31
			for _, day := range settings.ReminderDays {
				if remaining <= int64(day)*86400 && day < threshold {
					threshold = day
				}
			}
			if threshold <= 30 {
				event = fmt.Sprintf("reminder-%d", threshold)
				title = "Subscription expiry reminder"
				body = fmt.Sprintf("Your subscription expires within %d day(s). Review your plan in My Account.", threshold)
			}
		}
		if event == "" {
			continue
		}
		tx, e := a.Store.DB.BeginTx(ctx, nil)
		if e != nil {
			return e
		}
		// Recheck state in the transaction so suspension/cancellation suppresses delivery.
		var status string
		var expiry int64
		e = tx.QueryRowContext(ctx, a.Store.Q("SELECT status,expires_at FROM subscriptions WHERE id=?"), s.id).Scan(&status, &expiry)
		if e != nil || status != "ACTIVE" || expiry != s.expires {
			tx.Rollback()
			if e != nil {
				return e
			}
			continue
		}
		if remaining <= 0 {
			_, e = tx.ExecContext(ctx, a.Store.Q("UPDATE subscriptions SET status='EXPIRED' WHERE id=? AND status='ACTIVE' AND expires_at<=?"), s.id, now.Unix())
		}
		if e == nil {
			e = a.notifyOnce(ctx, tx, fmt.Sprintf("subscription:%s:%d:%s", s.id, s.expires, event), s.user, title, body)
		}
		if e != nil {
			tx.Rollback()
			return e
		}
		if e = tx.Commit(); e != nil {
			return e
		}
	}
	return nil
}
func (a *App) startReminders(ctx context.Context) {
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			if ctx.Err() != nil {
				return
			}
			a.logError(a.runReminders(ctx, time.Now()))
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}
