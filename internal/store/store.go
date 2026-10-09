// Package store persists the library in SQLite.
//
// It is the only package that contains SQL. Queries are written by hand in
// queries/ and typed by sqlc (ADR 0005); rows are mapped to core types here.
// Writes go through a single connection and reads through a separate pool
// (ADR 0004).
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path/filepath"
	"sort"
	"strings"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/Tsuky44/sorraa/internal/store/sqlcgen"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// Store is the SQLite database of one sorraa instance.
type Store struct {
	write *sql.DB
	read  *sql.DB
}

// Open opens (creating it when missing) the database file at path and
// brings its schema up to date.
func Open(ctx context.Context, path string) (*Store, error) {
	write, err := openPool(path, 1)
	if err != nil {
		return nil, err
	}
	read, err := openPool(path, 4)
	if err != nil {
		return nil, errors.Join(err, write.Close())
	}
	s := &Store{write: write, read: read}
	if err := s.migrate(ctx); err != nil {
		return nil, errors.Join(fmt.Errorf("migrate %s: %w", path, err), s.Close())
	}

	return s, nil
}

// Close releases both connection pools.
func (s *Store) Close() error {
	return errors.Join(s.read.Close(), s.write.Close())
}

func openPool(path string, maxConns int) (*sql.DB, error) {
	pragmas := url.Values{}
	for _, pragma := range []string{
		"journal_mode(WAL)",
		"foreign_keys(ON)",
		"busy_timeout(5000)",
		"synchronous(NORMAL)",
	} {
		pragmas.Add("_pragma", pragma)
	}
	dsn := "file:" + filepath.ToSlash(path) + "?" + pragmas.Encode()

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	db.SetMaxOpenConns(maxConns)

	return db, nil
}

// migrate applies, in order and one transaction each, every embedded
// migration the database has not recorded yet (ADR 0006).
func (s *Store) migrate(ctx context.Context) error {
	const createTable = `CREATE TABLE IF NOT EXISTS schema_migrations (
		name       TEXT PRIMARY KEY,
		applied_at INTEGER NOT NULL DEFAULT (unixepoch())
	) STRICT`
	if _, err := s.write.ExecContext(ctx, createTable); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		return fmt.Errorf("list migrations: %w", err)
	}
	sort.Strings(names)

	for _, name := range names {
		if err := s.applyMigration(ctx, name); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}

	return nil
}

func (s *Store) applyMigration(ctx context.Context, file string) error {
	name := strings.TrimPrefix(file, "migrations/")
	script, err := migrationFiles.ReadFile(file)
	if err != nil {
		return fmt.Errorf("read: %w", err)
	}

	return s.inTx(ctx, func(tx *sql.Tx) error {
		var applied int
		row := tx.QueryRowContext(ctx, `SELECT count(*) FROM schema_migrations WHERE name = ?`, name)
		if err := row.Scan(&applied); err != nil {
			return fmt.Errorf("look up: %w", err)
		}
		if applied > 0 {
			return nil
		}
		if _, err := tx.ExecContext(ctx, string(script)); err != nil {
			return fmt.Errorf("apply: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (name) VALUES (?)`, name); err != nil {
			return fmt.Errorf("record: %w", err)
		}

		return nil
	})
}

// inTx runs fn in a write transaction, committed when fn returns nil and
// rolled back otherwise.
func (s *Store) inTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.write.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	if err := fn(tx); err != nil {
		return errors.Join(err, ignoreTxDone(tx.Rollback()))
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	return nil
}

func ignoreTxDone(err error) error {
	if errors.Is(err, sql.ErrTxDone) {
		return nil
	}

	return err
}

func (s *Store) reader() *sqlcgen.Queries {
	return sqlcgen.New(s.read)
}

func isForeignKeyViolation(err error) bool {
	var sqliteErr *sqlite.Error

	return errors.As(err, &sqliteErr) && sqliteErr.Code() == sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY
}

func isUniqueViolation(err error) bool {
	var sqliteErr *sqlite.Error

	return errors.As(err, &sqliteErr) && sqliteErr.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE
}
