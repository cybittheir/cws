package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"corporate-workspace/internal/domain"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

type Store struct {
	db *sql.DB
}

func Open(path string, seedDemoData bool) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}

	db.SetMaxOpenConns(1)

	s := &Store{db: db}

	if _, err := db.Exec("PRAGMA foreign_keys = ON; PRAGMA busy_timeout = 5000;"); err != nil {
		_ = db.Close()
		return nil, err
	}

	if err := s.migrate(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}

	if seedDemoData {
		if err := s.seed(context.Background()); err != nil {
			_ = db.Close()
			return nil, err
		}
	}

	if err := s.DeleteExpiredSessions(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}

	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS schema_migrations (
	version TEXT PRIMARY KEY,
	applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
)`); err != nil {
		return err
	}

	entries, err := fs.ReadDir(migrationFS, "migrations")
	if err != nil {
		return err
	}

	var names []string
	for _, entry := range entries {
		if entry.IsDir() || !isUpMigration(entry.Name()) {
			continue
		}

		names = append(names, entry.Name())
	}
	sort.Strings(names)

	for _, name := range names {
		var applied int

		if err := s.db.QueryRowContext(
			ctx,
			"SELECT count(*) FROM schema_migrations WHERE version = ?",
			name,
		).Scan(&applied); err != nil {
			return err
		}

		if applied > 0 {
			continue
		}

		migration, err := migrationFS.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}

		if _, err := s.db.ExecContext(ctx, "PRAGMA foreign_keys = OFF"); err != nil {
			return fmt.Errorf("disable foreign keys for migration %s: %w", name, err)
		}

		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			_, _ = s.db.ExecContext(ctx, "PRAGMA foreign_keys = ON")
			return err
		}

		if _, err = tx.ExecContext(ctx, string(migration)); err != nil {
			_ = tx.Rollback()
			_, _ = s.db.ExecContext(ctx, "PRAGMA foreign_keys = ON")
			return fmt.Errorf("apply migration %s: %w", name, err)
		}

		if _, err = tx.ExecContext(
			ctx,
			"INSERT INTO schema_migrations(version) VALUES (?)",
			name,
		); err != nil {
			_ = tx.Rollback()
			_, _ = s.db.ExecContext(ctx, "PRAGMA foreign_keys = ON")
			return fmt.Errorf("record migration %s: %w", name, err)
		}

		if err = tx.Commit(); err != nil {
			_, _ = s.db.ExecContext(ctx, "PRAGMA foreign_keys = ON")
			return fmt.Errorf("commit migration %s: %w", name, err)
		}

		if _, err = s.db.ExecContext(ctx, "PRAGMA foreign_keys = ON"); err != nil {
			return fmt.Errorf("enable foreign keys after migration %s: %w", name, err)
		}
	}

	return nil
}

// isUpMigration reports whether a migration file should be applied on startup.
// Only forward migrations are applied: legacy files use a plain .sql suffix,
// newer ones use .up.sql. Rollback files must never run automatically.
func isUpMigration(name string) bool {
	if !strings.HasSuffix(name, ".sql") {
		return false
	}

	return !strings.HasSuffix(name, ".down.sql")
}

func (s *Store) UserByEmail(ctx context.Context, email string) (domain.User, error) {
	var user domain.User

	err := s.db.QueryRowContext(ctx, `
		SELECT id, email, first_name, last_name, middle_name
		FROM users
		WHERE email = ?
	`, email).Scan(
		&user.ID,
		&user.Email,
		&user.FirstName,
		&user.LastName,
		&user.MiddleName,
	)

	if err != nil {
		return domain.User{}, err
	}

	return user, nil
}
