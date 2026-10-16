package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// OwnerTransfer is private deployment data. It contains a password hash, never a password.
// It must not be committed, served by HTTP, or included in deployment source archives.
type OwnerTransfer struct {
	Version      int    `json:"version"`
	OwnerID      string `json:"owner_id"`
	Email        string `json:"email"`
	Name         string `json:"name"`
	PasswordHash string `json:"password_hash"`
	Role         string `json:"role"`
	Enabled      bool   `json:"enabled"`
	Credits      int    `json:"real_credits"`
	Theme        string `json:"theme"`
	Region       string `json:"region"`
	CreatedAt    string `json:"created_at"`
}

func (s *Store) RequireOwner(ctx context.Context) error {
	var role string
	var enabled int
	err := s.Row(ctx, "SELECT u.role,u.enabled FROM bootstrap_guard b JOIN users u ON u.id=b.user_id WHERE b.id=1").Scan(&role, &enabled)
	if err != nil || role != "SUPER_ADMIN" || enabled != 1 {
		return errors.New("PRODUCTION_OWNER_REQUIRED: import your existing owner account or run the one-time bootstrap before starting production")
	}
	return nil
}

// EnsureInitialOwner is an explicit deployment bootstrap, never an account reset.
func (a *App) EnsureInitialOwner(ctx context.Context, email, name, password string) error {
	if a.Store.RequireOwner(ctx) == nil {
		return nil
	}
	_, err := a.BootstrapOwner(ctx, email, name, password)
	if err != nil {
		return errors.New("INITIAL_OWNER_SETUP_FAILED: provide private bootstrap credentials for a new database; existing owners cannot be replaced")
	}
	return a.Store.RequireOwner(ctx)
}

func (a *App) ExportOwner(ctx context.Context, path string) error {
	var b OwnerTransfer
	var enabled, reserved int
	err := a.Store.Row(ctx, "SELECT u.id,u.email,u.name,u.password_hash,u.role,u.enabled,u.real_credits,u.real_reserved,u.theme,u.region,u.created_at FROM bootstrap_guard g JOIN users u ON u.id=g.user_id WHERE g.id=1").Scan(&b.OwnerID, &b.Email, &b.Name, &b.PasswordHash, &b.Role, &enabled, &b.Credits, &reserved, &b.Theme, &b.Region, &b.CreatedAt)
	if err != nil {
		return errors.New("OWNER_NOT_FOUND")
	}
	b.Version = 1
	b.Enabled = enabled == 1
	if b.Role != "SUPER_ADMIN" || !b.Enabled || reserved != 0 {
		return errors.New("OWNER_TRANSFER_REQUIRES_ENABLED_OWNER_WITH_NO_PENDING_RESERVATIONS")
	}
	if err = validateOwnerTransfer(b); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return errors.New("OWNER_EXPORT_DESTINATION_MUST_BE_NEW")
	}
	success := false
	defer func() {
		f.Close()
		if !success {
			os.Remove(path)
		}
	}()
	if _, err = f.Write(append(raw, '\n')); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	success = true
	return nil
}

var ownerIDPattern = regexp.MustCompile(`^[a-f0-9]{48}$`)

func validateOwnerTransfer(b OwnerTransfer) error {
	_, dateErr := time.Parse(time.RFC3339Nano, b.CreatedAt)
	cost, hashErr := bcrypt.Cost([]byte(b.PasswordHash))
	if b.Version != 1 || !ownerIDPattern.MatchString(b.OwnerID) || !validEmail(b.Email) || b.Email != strings.ToLower(strings.TrimSpace(b.Email)) || len(b.Name) < 1 || len(b.Name) > 100 || b.Role != "SUPER_ADMIN" || !b.Enabled || b.Credits < 0 || dateErr != nil || hashErr != nil || cost < 12 || (b.Theme != "light" && b.Theme != "dark" && b.Theme != "system") || len(b.Region) < 2 || len(b.Region) > 10 {
		return errors.New("INVALID_OWNER_TRANSFER")
	}
	return nil
}

func (a *App) ImportOwner(ctx context.Context, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return errors.New("OWNER_TRANSFER_NOT_READABLE")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 131072 {
		return errors.New("OWNER_TRANSFER_REQUIRES_PRIVATE_FILE_PERMISSIONS_0600")
	}
	dec := json.NewDecoder(io.LimitReader(f, 131073))
	dec.DisallowUnknownFields()
	var b OwnerTransfer
	if err = dec.Decode(&b); err != nil {
		return errors.New("INVALID_OWNER_TRANSFER")
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		return errors.New("INVALID_OWNER_TRANSFER")
	}
	if err = validateOwnerTransfer(b); err != nil {
		return err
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
	var id, email, hash, role string
	var enabled int
	err = tx.QueryRowContext(ctx, "SELECT u.id,u.email,u.password_hash,u.role,u.enabled FROM bootstrap_guard b JOIN users u ON u.id=b.user_id WHERE b.id=1").Scan(&id, &email, &hash, &role, &enabled)
	if err == nil {
		// Re-import never rolls an existing owner back to an older password or balance.
		if id == b.OwnerID && email == b.Email && hash == b.PasswordHash && role == "SUPER_ADMIN" && enabled == 1 {
			return nil
		}
		return errors.New("OWNER_ALREADY_INSTALLED: existing identity or credentials differ; no account changed")
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var count int
	if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM users WHERE role='SUPER_ADMIN'").Scan(&count); err != nil {
		return err
	}
	if count != 0 {
		return errors.New("EXISTING_SUPER_ADMIN: use an account-preserving database migration instead")
	}
	_, err = tx.ExecContext(ctx, a.Store.Q("INSERT INTO users(id,email,name,password_hash,role,enabled,real_credits,real_reserved,theme,region,created_at) VALUES(?,?,?,?,'SUPER_ADMIN',1,?,0,?,?,?)"), b.OwnerID, b.Email, b.Name, b.PasswordHash, b.Credits, b.Theme, b.Region, b.CreatedAt)
	if err != nil {
		return errors.New("OWNER_IMPORT_CONFLICT: account identifier or email already exists; no account changed")
	}
	_, err = tx.ExecContext(ctx, a.Store.Q("INSERT INTO bootstrap_guard(id,user_id) VALUES(1,?)"), b.OwnerID)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, a.Store.Q("INSERT INTO credit_ledger(id,user_id,batch_id,kind,mode,amount,created_at) VALUES(?,?,?,'grant','real',?,?)"), ID(), b.OwnerID, "owner-import-"+b.OwnerID, b.Credits, Now())
	if err != nil {
		return err
	}
	if err = a.audit(ctx, tx, b.OwnerID, "owner.import", b.OwnerID, ID(), nil, map[string]string{"email": b.Email, "role": "SUPER_ADMIN", "source": "private_owner_transfer"}); err != nil {
		return err
	}
	return tx.Commit()
}
