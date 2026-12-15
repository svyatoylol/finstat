package transaction

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

func (r *PostgresRepository) AddTransfer(ctx context.Context, userID int64, transfer Transfer, key string) (Transfer, bool, error) {
	const inserted = `INSERT INTO account_transfers
		(user_id, from_account_id, to_account_id, amount, transfer_date, idempotency_key)
		SELECT $1::bigint, NULLIF($2::bigint, 0), NULLIF($3::bigint, 0), $4::numeric, $5::date, NULLIF($6::text, '')
		WHERE ($2 = 0 OR EXISTS (SELECT 1 FROM capital_items WHERE user_id = $1 AND id = $2 AND kind IN ('bank', 'cash', 'savings')))
		  AND ($3 = 0 OR EXISTS (SELECT 1 FROM capital_items WHERE user_id = $1 AND id = $3 AND kind IN ('bank', 'cash', 'savings')))
		ON CONFLICT (user_id, idempotency_key) DO NOTHING
		RETURNING id`
	err := r.db.QueryRowContext(ctx, inserted, userID, transfer.FromAccountID, transfer.ToAccountID,
		transfer.Amount, transfer.Date, key).Scan(&transfer.ID)
	if err == nil {
		return transfer, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Transfer{}, false, fmt.Errorf("insert transfer: %w", err)
	}
	if key == "" {
		return Transfer{}, false, ErrCapitalNotFound
	}

	// Read after the INSERT so this statement sees a concurrent request's committed row.
	const existing = `SELECT id, COALESCE(from_account_id, 0), COALESCE(to_account_id, 0),
		amount, to_char(transfer_date, 'YYYY-MM-DD')
		FROM account_transfers WHERE user_id = $1 AND idempotency_key = $2`
	var saved Transfer
	err = r.db.QueryRowContext(ctx, existing, userID, key).Scan(&saved.ID, &saved.FromAccountID,
		&saved.ToAccountID, &saved.Amount, &saved.Date)
	if errors.Is(err, sql.ErrNoRows) {
		return Transfer{}, false, ErrCapitalNotFound
	}
	if err != nil {
		return Transfer{}, false, fmt.Errorf("get existing transfer: %w", err)
	}
	if !saved.sameMovement(transfer) {
		return Transfer{}, false, ErrTransferConflict
	}
	return saved, false, nil
}
