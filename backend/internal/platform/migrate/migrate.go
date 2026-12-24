package migrate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const migrationAdvisoryLockID int64 = 7283940129384

// Migration represents a single immutable SQL migration file.
type Migration struct {
	Version  int64
	Name     string
	Filename string
	SQL      string
	Checksum string
}

// StatusEntry describes whether a migration has been applied to PostgreSQL.
type StatusEntry struct {
	Version   int64
	Name      string
	Checksum  string
	Applied   bool
	AppliedAt *time.Time
}

// Runner applies and audits versioned SQL migrations against PostgreSQL.
type Runner struct {
	pool       *pgxpool.Pool
	migrations []Migration
}

// NewRunner parses and validates all *.up.sql files from fsys.
func NewRunner(pool *pgxpool.Pool, fsys fs.FS) (*Runner, error) {
	if pool == nil {
		return nil, errors.New("postgres pool is required")
	}
	migrations, err := LoadMigrations(fsys)
	if err != nil {
		return nil, err
	}
	return &Runner{
		pool:       pool,
		migrations: migrations,
	}, nil
}

// LoadMigrations reads, validates, and sorts all *.up.sql migration files from fsys.
func LoadMigrations(fsys fs.FS) ([]Migration, error) {
	if fsys == nil {
		return nil, errors.New("migration filesystem is required")
	}

	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("read migration directory: %w", err)
	}

	seenVersions := make(map[int64]string)
	migrations := make([]Migration, 0, len(entries))

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		filename := entry.Name()
		if !strings.HasSuffix(filename, ".up.sql") {
			continue
		}

		version, name, err := parseFilename(filename)
		if err != nil {
			return nil, err
		}
		if prev, exists := seenVersions[version]; exists {
			return nil, fmt.Errorf("duplicate migration version %d (%s and %s)", version, prev, filename)
		}
		seenVersions[version] = filename

		raw, err := fs.ReadFile(fsys, path.Clean(filename))
		if err != nil {
			return nil, fmt.Errorf("read migration %s: %w", filename, err)
		}
		sqlText := strings.TrimSpace(string(raw))
		if sqlText == "" {
			return nil, fmt.Errorf("migration %s must not be empty", filename)
		}

		migrations = append(migrations, Migration{
			Version:  version,
			Name:     name,
			Filename: filename,
			SQL:      sqlText,
			Checksum: sha256Hex(raw),
		})
	}

	slices.SortFunc(migrations, func(a, b Migration) int {
		switch {
		case a.Version < b.Version:
			return -1
		case a.Version > b.Version:
			return 1
		default:
			return 0
		}
	})

	return migrations, nil
}

func parseFilename(filename string) (int64, string, error) {
	base := strings.TrimSuffix(filename, ".up.sql")
	idx := strings.IndexByte(base, '_')
	if idx <= 0 || idx == len(base)-1 {
		return 0, "", fmt.Errorf("invalid migration filename %q: expected <version>_<name>.up.sql", filename)
	}

	versionStr := base[:idx]
	name := base[idx+1:]

	version, err := strconv.ParseInt(versionStr, 10, 64)
	if err != nil || version <= 0 {
		return 0, "", fmt.Errorf("invalid migration version in %q: must be positive integer", filename)
	}
	return version, name, nil
}

func sha256Hex(data []byte) string {
	// Normalize CRLF to LF so checksums remain identical across Windows and Linux builds.
	normalized := strings.ReplaceAll(string(data), "\r\n", "\n")
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}

type appliedRecord struct {
	version   int64
	name      string
	checksum  string
	appliedAt time.Time
}

// Up acquires a PostgreSQL advisory lock, verifies applied migration checksums,
// and applies every pending migration transactionally. It returns the count applied.
func (r *Runner) Up(ctx context.Context) (int, error) {
	conn, err := r.pool.Acquire(ctx)
	if err != nil {
		return 0, fmt.Errorf("acquire migration connection: %w", err)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", migrationAdvisoryLockID); err != nil {
		return 0, fmt.Errorf("acquire migration advisory lock: %w", err)
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_, _ = conn.Exec(unlockCtx, "SELECT pg_advisory_unlock($1)", migrationAdvisoryLockID)
	}()

	if err := ensureTrackingTable(ctx, conn); err != nil {
		return 0, err
	}

	applied, err := fetchApplied(ctx, conn)
	if err != nil {
		return 0, err
	}

	if err := verifyImmutability(r.migrations, applied); err != nil {
		return 0, err
	}

	appliedCount := 0
	for _, m := range r.migrations {
		if _, exists := applied[m.Version]; exists {
			continue
		}

		tx, err := conn.Begin(ctx)
		if err != nil {
			return appliedCount, fmt.Errorf("begin migration %06d (%s): %w", m.Version, m.Name, err)
		}

		if _, err := tx.Exec(ctx, m.SQL); err != nil {
			_ = tx.Rollback(ctx)
			return appliedCount, fmt.Errorf("execute migration %06d (%s): %w", m.Version, m.Name, err)
		}

		if _, err := tx.Exec(
			ctx,
			`INSERT INTO schema_migrations (version, name, checksum) VALUES ($1, $2, $3)`,
			m.Version,
			m.Name,
			m.Checksum,
		); err != nil {
			_ = tx.Rollback(ctx)
			return appliedCount, fmt.Errorf("record migration %06d (%s): %w", m.Version, m.Name, err)
		}

		if err := tx.Commit(ctx); err != nil {
			return appliedCount, fmt.Errorf("commit migration %06d (%s): %w", m.Version, m.Name, err)
		}

		appliedCount++
	}

	return appliedCount, nil
}

// Status reports applied and pending migrations and verifies checksum immutability.
func (r *Runner) Status(ctx context.Context) ([]StatusEntry, error) {
	conn, err := r.pool.Acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("acquire migration connection: %w", err)
	}
	defer conn.Release()

	if err := ensureTrackingTable(ctx, conn); err != nil {
		return nil, err
	}

	applied, err := fetchApplied(ctx, conn)
	if err != nil {
		return nil, err
	}

	if err := verifyImmutability(r.migrations, applied); err != nil {
		return nil, err
	}

	status := make([]StatusEntry, 0, len(r.migrations))
	for _, m := range r.migrations {
		entry := StatusEntry{
			Version:  m.Version,
			Name:     m.Name,
			Checksum: m.Checksum,
		}
		if rec, ok := applied[m.Version]; ok {
			t := rec.appliedAt
			entry.Applied = true
			entry.AppliedAt = &t
		}
		status = append(status, entry)
	}
	return status, nil
}

func ensureTrackingTable(ctx context.Context, conn *pgxpool.Conn) error {
	const ddl = `
CREATE TABLE IF NOT EXISTS schema_migrations (
	version    BIGINT      PRIMARY KEY,
	name       TEXT        NOT NULL,
	checksum   TEXT        NOT NULL,
	applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);`
	if _, err := conn.Exec(ctx, ddl); err != nil {
		return fmt.Errorf("ensure schema_migrations table: %w", err)
	}
	return nil
}

func fetchApplied(ctx context.Context, conn *pgxpool.Conn) (map[int64]appliedRecord, error) {
	rows, err := conn.Query(ctx, `SELECT version, name, checksum, applied_at FROM schema_migrations ORDER BY version ASC`)
	if err != nil {
		return nil, fmt.Errorf("query schema_migrations: %w", err)
	}
	defer rows.Close()

	applied := make(map[int64]appliedRecord)
	for rows.Next() {
		var rec appliedRecord
		if err := rows.Scan(&rec.version, &rec.name, &rec.checksum, &rec.appliedAt); err != nil {
			return nil, fmt.Errorf("scan schema_migrations row: %w", err)
		}
		applied[rec.version] = rec
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate schema_migrations: %w", err)
	}
	return applied, nil
}

func verifyImmutability(migrations []Migration, applied map[int64]appliedRecord) error {
	byVersion := make(map[int64]Migration, len(migrations))
	for _, m := range migrations {
		byVersion[m.Version] = m
	}

	for version, rec := range applied {
		m, exists := byVersion[version]
		if !exists {
			return fmt.Errorf("applied migration %06d (%s) is missing from migration files", version, rec.name)
		}
		if m.Checksum != rec.checksum {
			return fmt.Errorf(
				"applied migration %06d (%s) checksum mismatch: applied migrations are immutable",
				version,
				rec.name,
			)
		}
	}
	return nil
}
