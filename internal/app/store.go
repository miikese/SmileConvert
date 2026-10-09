package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/miikese/smartconvert/migrations"
	_ "modernc.org/sqlite"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Store struct {
	DB       *sql.DB
	Postgres bool
}

func OpenStore(dsn string) (*Store, error) {
	pg := strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://")
	driver := "sqlite"
	if pg {
		driver = "pgx"
	} else if dsn != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(dsn), 0700); err != nil {
			return nil, err
		}
		f, err := os.OpenFile(dsn, os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			return nil, err
		}
		f.Close()
		os.Chmod(dsn, 0600)
		dsn += "?_pragma=foreign_keys(1)&_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)"
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, err
	}
	success := false
	defer func() {
		if !success {
			db.Close()
		}
	}()
	db.SetMaxOpenConns(1)
	if pg {
		db.SetMaxOpenConns(8)
	}
	s := &Store{db, pg}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err = db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		db.Close()
		return nil, err
	}
	defer tx.Rollback()
	if pg {
		if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(20261009)"); err != nil {
			return nil, err
		}
	}
	if _, err = tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY)"); err != nil {
		db.Close()
		return nil, err
	}
	files, _ := migrations.Files.ReadDir(".")
	sort.Slice(files, func(i, j int) bool { return files[i].Name() < files[j].Name() })
	for _, file := range files {
		if !strings.HasSuffix(file.Name(), ".sql") {
			continue
		}
		version, e := strconv.Atoi(strings.SplitN(file.Name(), "_", 2)[0])
		if e != nil {
			return nil, e
		}
		var applied int
		e = tx.QueryRowContext(ctx, s.Q("SELECT version FROM schema_migrations WHERE version=?"), version).Scan(&applied)
		if e == nil {
			continue
		}
		if e != sql.ErrNoRows {
			return nil, e
		}
		raw, e := migrations.Files.ReadFile(file.Name())
		if e != nil {
			return nil, e
		}
		for _, statement := range strings.Split(string(raw), ";") {
			if strings.TrimSpace(statement) != "" {
				if _, err = tx.ExecContext(ctx, statement); err != nil {
					tx.Rollback()
					db.Close()
					return nil, err
				}
			}
		}
		if _, err = tx.ExecContext(ctx, s.Q("INSERT INTO schema_migrations(version) VALUES(?) ON CONFLICT DO NOTHING"), version); err != nil {
			return nil, err
		}
	}
	if err = seedBookmakers(ctx, tx, s); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		db.Close()
		return nil, err
	}
	success = true
	return s, nil
}
func (s *Store) Q(q string) string {
	if !s.Postgres {
		return q
	}
	i := 0
	return strings.Map(func(r rune) rune { return r }, replacePlaceholders(q, &i))
}
func replacePlaceholders(q string, i *int) string {
	var b strings.Builder
	for _, r := range q {
		if r == '?' {
			*i++
			fmt.Fprintf(&b, "$%d", *i)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}
func (s *Store) Exec(ctx context.Context, q string, args ...any) (sql.Result, error) {
	return s.DB.ExecContext(ctx, s.Q(q), args...)
}
func (s *Store) Row(ctx context.Context, q string, args ...any) *sql.Row {
	return s.DB.QueryRowContext(ctx, s.Q(q), args...)
}
func (s *Store) Rows(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	return s.DB.QueryContext(ctx, s.Q(q), args...)
}
func ID() string {
	b := make([]byte, 24)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b)
}
func Hash(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func Now() string          { return time.Now().UTC().Format(time.RFC3339Nano) }
func JSON(v any) string    { b, _ := json.Marshal(v); return string(b) }
