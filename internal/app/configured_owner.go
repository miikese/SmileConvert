package app

import (
	"context"
	"database/sql"
	"errors"
	"golang.org/x/crypto/bcrypt"
	"strings"
)

// EnsureConfiguredOwner installs deployment-owned credentials from private runtime
// settings. It preserves an existing owner's ID, balances, history and guard.
func (a *App) EnsureConfiguredOwner(ctx context.Context, email, name, hash string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	name = strings.TrimSpace(name)
	cost, err := bcrypt.Cost([]byte(hash))
	if !validEmail(email) || name == "" || len(name) > 100 || err != nil || cost < 12 || cost > 16 {
		return errors.New("INVALID_CONFIGURED_OWNER")
	}
	tx, err := a.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if a.Store.Postgres {
		if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(20261010)"); err != nil {
			return err
		}
	}
	var id, priorEmail, priorHash string
	err = tx.QueryRowContext(ctx, "SELECT u.id,u.email,u.password_hash FROM bootstrap_guard b JOIN users u ON u.id=b.user_id WHERE b.id=1").Scan(&id, &priorEmail, &priorHash)
	if err == nil {
		if priorEmail != email {
			return errors.New("CONFIGURED_OWNER_EMAIL_MISMATCH")
		}
		if priorHash == hash {
			return nil
		}
		if _, err = tx.ExecContext(ctx, a.Store.Q("UPDATE users SET password_hash=?,role='SUPER_ADMIN',enabled=1 WHERE id=?"), hash, id); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, a.Store.Q("DELETE FROM sessions WHERE user_id=?"), id); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, a.Store.Q("DELETE FROM password_resets WHERE user_id=?"), id); err != nil {
			return err
		}
	} else if errors.Is(err, sql.ErrNoRows) {
		var others int
		if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM users WHERE role='SUPER_ADMIN'").Scan(&others); err != nil {
			return err
		}
		if others > 0 {
			return errors.New("EXISTING_OWNER_REQUIRES_GUARD")
		}
		// A pre-existing account with the configured email keeps its identity/data.
		err = tx.QueryRowContext(ctx, a.Store.Q("SELECT id FROM users WHERE email=?"), email).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			var free int
			if err = tx.QueryRowContext(ctx, "SELECT free_limit FROM application_settings WHERE id=1").Scan(&free); err != nil {
				return err
			}
			id = ID()
			if _, err = tx.ExecContext(ctx, a.Store.Q("INSERT INTO users(id,email,name,password_hash,role,real_credits,created_at) VALUES(?,?,?,?,'SUPER_ADMIN',?,?)"), id, email, name, hash, free, Now()); err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, a.Store.Q("INSERT INTO credit_ledger(id,user_id,batch_id,kind,mode,amount,created_at) VALUES(?,?,?,'grant','real',?,?)"), ID(), id, "signup-"+id, free, Now()); err != nil {
				return err
			}
		} else if err == nil {
			if _, err = tx.ExecContext(ctx, a.Store.Q("UPDATE users SET password_hash=?,role='SUPER_ADMIN',enabled=1 WHERE id=?"), hash, id); err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, a.Store.Q("DELETE FROM sessions WHERE user_id=?"), id); err != nil {
				return err
			}
		} else {
			return err
		}
		if _, err = tx.ExecContext(ctx, a.Store.Q("INSERT INTO bootstrap_guard(id,user_id) VALUES(1,?)"), id); err != nil {
			return err
		}
	} else {
		return err
	}
	if err = a.audit(ctx, tx, id, "owner.credentials.configure", id, ID(), nil, map[string]string{"source": "private_runtime_settings"}); err != nil {
		return err
	}
	return tx.Commit()
}
