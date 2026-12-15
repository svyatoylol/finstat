package transaction

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

const capitalColumns = `id, kind, name, amount, annual_rate,
	COALESCE(to_char(started_on, 'YYYY-MM-DD'), ''), COALESCE(to_char(matures_on, 'YYYY-MM-DD'), ''),
	CASE WHEN funded_from_default THEN 0 ELSE source_account_id END,
	COALESCE(to_char(closed_on, 'YYYY-MM-DD'), ''),
	CASE WHEN closed_on IS NOT NULL THEN COALESCE(destination_account_id, 0) END, payout`

func capitalScanTargets(item *CapitalItem) []any {
	return []any{&item.ID, &item.Kind, &item.Name, &item.Amount, &item.AnnualRate,
		&item.StartedOn, &item.MaturesOn, &item.SourceAccountID, &item.ClosedOn, &item.DestinationAccountID, &item.Payout}
}

func (r *PostgresRepository) AddCapitalItem(ctx context.Context, userID int64, item CapitalItem) (CapitalItem, error) {
	const q = `INSERT INTO capital_items
	(user_id, kind, name, amount, annual_rate, started_on, matures_on, source_account_id, funded_from_default)
	VALUES ($1, $2, $3, $4, $5, NULLIF($6, '')::date, NULLIF($7, '')::date,
	        NULLIF($8::bigint, 0), COALESCE($8 = 0, FALSE))
	RETURNING ` + capitalColumns
	var saved CapitalItem
	err := r.db.QueryRowContext(ctx, q, userID, item.Kind, item.Name, item.Amount,
		item.AnnualRate, item.StartedOn, item.MaturesOn, item.SourceAccountID).Scan(capitalScanTargets(&saved)...)
	saved.Balance = item.Balance
	saved.AccruedInterest = item.AccruedInterest
	return saved, err
}

func (r *PostgresRepository) CapitalItems(ctx context.Context, userID int64) ([]CapitalItem, error) {
	const q = `WITH items AS (
		SELECT id, kind, name, amount, annual_rate, started_on, matures_on,
		       source_account_id, funded_from_default, closed_on, destination_account_id, payout
		FROM capital_items WHERE user_id = $1
		UNION ALL SELECT 0, 'bank', 'Основной', 0, NULL, NULL, NULL, NULL, FALSE, NULL, NULL, NULL
	), entries AS (
		SELECT account_id, CASE WHEN type = 'incoming' THEN amount ELSE -amount END AS delta
		FROM transactions WHERE user_id = $1
		UNION ALL SELECT from_account_id, -amount FROM account_transfers WHERE user_id = $1
		UNION ALL SELECT to_account_id, amount FROM account_transfers WHERE user_id = $1
	), activity AS (
		SELECT COALESCE(account_id, 0) AS account_id, SUM(delta) AS delta
		FROM entries GROUP BY COALESCE(account_id, 0)
	)
	SELECT ` + capitalColumns + `, COALESCE(activity.delta, 0)
	FROM items LEFT JOIN activity ON activity.account_id = items.id ORDER BY items.id`
	rows, err := r.db.QueryContext(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]CapitalItem, 0)
	for rows.Next() {
		var item CapitalItem
		if err := rows.Scan(append(capitalScanTargets(&item), &item.activity)...); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	applyDepositTransfers(items)
	return items, nil
}

func (r *PostgresRepository) SetInvestmentValue(ctx context.Context, userID, id int64, amount Money) (CapitalItem, error) {
	const q = `UPDATE capital_items SET amount = $3 WHERE user_id = $1 AND id = $2 AND kind = 'investment'
	RETURNING ` + capitalColumns
	var item CapitalItem
	err := r.db.QueryRowContext(ctx, q, userID, id, amount).Scan(capitalScanTargets(&item)...)
	if errors.Is(err, sql.ErrNoRows) {
		return CapitalItem{}, ErrCapitalNotFound
	}
	item.Balance = item.Amount
	return item, err
}

func (r *PostgresRepository) CloseCapitalDeposit(ctx context.Context, userID, id, destination int64, date string, payout Money) (CapitalItem, error) {
	const q = `UPDATE capital_items SET closed_on = $4::date, destination_account_id = NULLIF($3::bigint, 0), payout = $5
	WHERE user_id = $1 AND id = $2 AND kind = 'deposit' AND closed_on IS NULL
	RETURNING ` + capitalColumns
	var item CapitalItem
	err := r.db.QueryRowContext(ctx, q, userID, id, destination, date, payout).Scan(capitalScanTargets(&item)...)
	if err == nil {
		return item, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return CapitalItem{}, fmt.Errorf("close deposit: %w", err)
	}
	// A concurrent request may have closed it after the service read the portfolio.
	const read = `SELECT ` + capitalColumns + ` FROM capital_items WHERE user_id = $1 AND id = $2 AND kind = 'deposit'`
	err = r.db.QueryRowContext(ctx, read, userID, id).Scan(capitalScanTargets(&item)...)
	if errors.Is(err, sql.ErrNoRows) {
		return CapitalItem{}, ErrCapitalNotFound
	}
	if err != nil {
		return CapitalItem{}, err
	}
	if item.DestinationAccountID == nil || *item.DestinationAccountID != destination {
		return CapitalItem{}, ErrDepositClosed
	}
	return item, nil
}
