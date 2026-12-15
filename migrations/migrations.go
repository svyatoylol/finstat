package migrations

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
)

//go:embed 001_init.sql
var InitialMigration string

//go:embed 002_operation_date.sql
var operationDateMigration string

//go:embed 003_capital.sql
var capitalMigration string

//go:embed 004_account_transfers.sql
var accountTransfersMigration string

//go:embed 005_transfer_history.sql
var transferHistoryMigration string

//go:embed 006_transfer_reversals.sql
var transferReversalsMigration string

func Apply(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Serialize schema changes when the API and CLI start together.
	const migrationLock int64 = 0x66696e73746174
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, migrationLock); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY)`); err != nil {
		return err
	}

	for index, migration := range []string{
		InitialMigration, operationDateMigration, capitalMigration, accountTransfersMigration, transferHistoryMigration,
		transferReversalsMigration,
	} {
		version := index + 1
		result, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version) VALUES ($1) ON CONFLICT DO NOTHING`, version)
		if err != nil {
			return err
		}
		inserted, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if inserted == 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, migration); err != nil {
			return fmt.Errorf("migration %d: %w", version, err)
		}
	}
	return tx.Commit()
}
