package transaction

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	_ "github.com/lib/pq"
)

var _ Repository = (*PostgresRepository)(nil)

type PostgresRepository struct {
	db *sql.DB
}

func NewPostgresRepository(db *sql.DB) *PostgresRepository {
	return &PostgresRepository{db: db}
}

const selectColumns = `id, user_id, type, amount, category, COALESCE(to_char(operation_date, 'YYYY-MM-DD'), ''), account_id`

func scanTransaction(row interface{ Scan(...any) error }) (Transaction, error) {
	var t Transaction
	err := row.Scan(&t.ID, &t.UserID, &t.Type, &t.Amount, &t.Category, &t.Date, &t.AccountID)
	return t, err
}

func (r *PostgresRepository) Add(ctx context.Context, t Transaction) (Transaction, error) {
	const q = `INSERT INTO transactions (user_id, type, amount, category, operation_date, account_id)
	           SELECT $1::bigint, $2::text, $3::numeric, $4::text, NULLIF($5, '')::date, NULLIF($6::bigint, 0)
	           WHERE $6 IS NULL OR $6 = 0 OR EXISTS (
	               SELECT 1 FROM capital_items WHERE user_id = $1 AND id = $6 AND kind IN ('bank', 'cash', 'savings'))
	           RETURNING ` + selectColumns

	out, err := scanTransaction(r.db.QueryRowContext(ctx, q, t.UserID, t.Type, t.Amount, t.Category, t.Date, t.AccountID))
	if errors.Is(err, sql.ErrNoRows) {
		return Transaction{}, ErrCapitalNotFound
	}
	if err != nil {
		return Transaction{}, fmt.Errorf("insert transaction: %w", err)
	}
	return out, nil
}

func (r *PostgresRepository) GetByID(ctx context.Context, userID, id int64) (Transaction, error) {
	const q = `SELECT ` + selectColumns + ` FROM transactions WHERE id = $1 AND user_id = $2`

	t, err := scanTransaction(r.db.QueryRowContext(ctx, q, id, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return Transaction{}, ErrNotFound
	}
	if err != nil {
		return Transaction{}, fmt.Errorf("get transaction %d: %w", id, err)
	}
	return t, nil
}

func (r *PostgresRepository) GetFiltered(ctx context.Context, f Filter) ([]Transaction, error) {
	query := `SELECT ` + selectColumns + ` FROM transactions WHERE user_id = $1`
	args := []any{f.UserID}

	if f.Type != nil {
		args = append(args, *f.Type)
		query += fmt.Sprintf(" AND type = $%d", len(args))
	}
	if f.Category != nil {
		args = append(args, *f.Category)
		query += fmt.Sprintf(" AND category = $%d", len(args))
	}
	if f.AfterID > 0 {
		args = append(args, f.AfterID)
		query += fmt.Sprintf(" AND id > $%d", len(args))
	}
	if f.From != "" {
		args = append(args, f.From)
		query += fmt.Sprintf(" AND operation_date >= $%d::date", len(args))
	}
	if f.To != "" {
		args = append(args, f.To)
		query += fmt.Sprintf(" AND operation_date <= $%d::date", len(args))
	}
	if f.AccountID != nil {
		args = append(args, *f.AccountID)
		query += fmt.Sprintf(" AND account_id IS NOT DISTINCT FROM NULLIF($%d::bigint, 0)", len(args))
	}
	query += " ORDER BY id"
	limit := f.Limit
	if limit <= 0 {
		limit = DefaultPageSize
	}
	args = append(args, limit)
	query += fmt.Sprintf(" LIMIT $%d", len(args))

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query transactions: %w", err)
	}
	defer rows.Close()

	var results []Transaction
	for rows.Next() {
		t, err := scanTransaction(rows)
		if err != nil {
			return nil, fmt.Errorf("scan transaction: %w", err)
		}
		results = append(results, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate transactions: %w", err)
	}
	return results, nil
}

func (r *PostgresRepository) GetBalance(ctx context.Context, userID int64) (Money, error) {
	const q = `SELECT COALESCE(SUM(CASE
		WHEN type = 'incoming' THEN amount
		WHEN type = 'outgoing' THEN -amount
		ELSE 0
	END), 0) FROM transactions WHERE user_id = $1`

	var balance Money
	if err := r.db.QueryRowContext(ctx, q, userID).Scan(&balance); err != nil {
		return Money{}, fmt.Errorf("get balance: %w", err)
	}
	return balance, nil
}

func (r *PostgresRepository) GetMonthlyTotals(ctx context.Context, userID int64, from, to string) (MonthlyReport, error) {
	const q = `WITH totals AS (
		SELECT GROUPING(category) = 1 AS is_total, COALESCE(category, '') AS category,
		       COALESCE(SUM(amount) FILTER (WHERE type = 'incoming'), 0) AS income,
		       COALESCE(SUM(amount) FILTER (WHERE type = 'outgoing'), 0) AS expenses
		FROM transactions
		WHERE user_id = $1 AND operation_date BETWEEN $2::date AND $3::date
		GROUP BY GROUPING SETS ((category), ())
	)
	SELECT is_total, category, income, expenses, income - expenses
	FROM totals ORDER BY category COLLATE "C"`

	rows, err := r.db.QueryContext(ctx, q, userID, from, to)
	if err != nil {
		return MonthlyReport{}, fmt.Errorf("query monthly report: %w", err)
	}
	defer rows.Close()

	report := MonthlyReport{Categories: []CategoryTotals{}}
	for rows.Next() {
		var isTotal bool
		var category CategoryTotals
		var net Money
		if err := rows.Scan(&isTotal, &category.Category, &category.Income, &category.Expenses, &net); err != nil {
			return MonthlyReport{}, fmt.Errorf("scan monthly report: %w", err)
		}
		if isTotal {
			report.Income, report.Expenses, report.Net = category.Income, category.Expenses, net
		} else {
			report.Categories = append(report.Categories, category)
		}
	}
	if err := rows.Err(); err != nil {
		return MonthlyReport{}, fmt.Errorf("iterate monthly report: %w", err)
	}
	return report, nil
}

func (r *PostgresRepository) Delete(ctx context.Context, userID, id int64) error {
	const q = `DELETE FROM transactions WHERE id = $1 AND user_id = $2`

	res, err := r.db.ExecContext(ctx, q, id, userID)
	if err != nil {
		return fmt.Errorf("delete transaction %d: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *PostgresRepository) Update(ctx context.Context, userID int64, t Transaction) (Transaction, error) {
	const q = `UPDATE transactions SET type = $1, amount = $2, category = $3,
	               operation_date = COALESCE(NULLIF($4, '')::date, operation_date),
	               account_id = CASE WHEN $7::bigint IS NULL THEN account_id ELSE NULLIF($7, 0) END
	           WHERE id = $5 AND user_id = $6
	           AND ($7 IS NULL OR $7 = 0 OR EXISTS (
	               SELECT 1 FROM capital_items WHERE user_id = $6 AND id = $7 AND kind IN ('bank', 'cash', 'savings')))
	           RETURNING ` + selectColumns

	out, err := scanTransaction(r.db.QueryRowContext(ctx, q, t.Type, t.Amount, t.Category, t.Date, t.ID, userID, t.AccountID))
	if errors.Is(err, sql.ErrNoRows) {
		return Transaction{}, ErrNotFound
	}
	if err != nil {
		return Transaction{}, fmt.Errorf("update transaction %d: %w", t.ID, err)
	}
	return out, nil
}
