package migrations

import (
	"context"
	"embed"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed *.sql
var files embed.FS

// Run applies or rolls back the single schema version atomically.
func Run(ctx context.Context, pool *pgxpool.Pool, direction string) error {
	if direction != "up" && direction != "down" {
		return fmt.Errorf("direction must be up or down")
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(50051)"); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY)"); err != nil {
		return err
	}
	var applied bool
	if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version=1)").Scan(&applied); err != nil {
		return err
	}
	if applied == (direction == "up") {
		return tx.Commit(ctx)
	}
	sql, err := files.ReadFile("001_init." + direction + ".sql")
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, string(sql)); err != nil {
		return fmt.Errorf("migration %s: %w", direction, err)
	}
	if direction == "up" {
		_, err = tx.Exec(ctx, "INSERT INTO schema_migrations VALUES (1)")
	} else {
		_, err = tx.Exec(ctx, "DELETE FROM schema_migrations WHERE version=1")
	}
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
