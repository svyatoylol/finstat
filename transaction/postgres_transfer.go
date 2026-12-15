package transaction

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

const transferColumns = `id, COALESCE(from_account_id, 0), COALESCE(to_account_id, 0),
	amount, to_char(transfer_date, 'YYYY-MM-DD')`

func scanTransfer(row interface{ Scan(...any) error }) (Transfer, error) {
	var transfer Transfer
	err := row.Scan(&transfer.ID, &transfer.FromAccountID, &transfer.ToAccountID, &transfer.Amount, &transfer.Date)
	return transfer, err
}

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
	const existing = `SELECT ` + transferColumns + ` FROM account_transfers WHERE user_id = $1 AND idempotency_key = $2`
	saved, err := scanTransfer(r.db.QueryRowContext(ctx, existing, userID, key))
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

func (r *PostgresRepository) ListTransfers(ctx context.Context, userID int64, filter TransferFilter) ([]Transfer, error) {
	const query = `SELECT ` + transferColumns + `
		FROM account_transfers
		WHERE user_id = $1 AND id > $2
		  AND ($3::bigint IS NULL
		       OR from_account_id IS NOT DISTINCT FROM NULLIF($3, 0)
		       OR to_account_id IS NOT DISTINCT FROM NULLIF($3, 0))
		  AND ($4 = '' OR transfer_date >= NULLIF($4, '')::date)
		  AND ($5 = '' OR transfer_date <= NULLIF($5, '')::date)
		ORDER BY id LIMIT $6`
	rows, err := r.db.QueryContext(ctx, query, userID, filter.AfterID, filter.AccountID, filter.From, filter.To, filter.Limit)
	if err != nil {
		return nil, fmt.Errorf("list transfers: %w", err)
	}
	defer rows.Close()
	transfers := make([]Transfer, 0)
	for rows.Next() {
		transfer, err := scanTransfer(rows)
		if err != nil {
			return nil, fmt.Errorf("scan transfer: %w", err)
		}
		transfers = append(transfers, transfer)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate transfers: %w", err)
	}
	return transfers, nil
}

func (r *PostgresRepository) GetTransfer(ctx context.Context, userID, id int64) (Transfer, error) {
	const query = `SELECT ` + transferColumns + ` FROM account_transfers WHERE user_id = $1 AND id = $2`
	transfer, err := scanTransfer(r.db.QueryRowContext(ctx, query, userID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Transfer{}, ErrTransferNotFound
	}
	if err != nil {
		return Transfer{}, fmt.Errorf("get transfer: %w", err)
	}
	return transfer, nil
}
