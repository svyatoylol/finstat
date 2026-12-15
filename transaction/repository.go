package transaction

import (
	"context"
	"errors"
)

var ErrNotFound = errors.New("transaction not found")

type Repository interface {
	Add(ctx context.Context, t Transaction) (Transaction, error)
	GetByID(ctx context.Context, userID, id int64) (Transaction, error)
	GetFiltered(ctx context.Context, f Filter) ([]Transaction, error)
	GetBalance(ctx context.Context, userID int64) (Money, error)
	GetMonthlyTotals(ctx context.Context, userID int64, from, to string) (MonthlyReport, error)
	Delete(ctx context.Context, userID, id int64) error
	Update(ctx context.Context, userID int64, t Transaction) (Transaction, error)
	AddCapitalItem(ctx context.Context, userID int64, item CapitalItem) (CapitalItem, error)
	CapitalItems(ctx context.Context, userID int64) ([]CapitalItem, error)
	SetInvestmentValue(ctx context.Context, userID, id int64, amount Money) (CapitalItem, error)
	CloseCapitalDeposit(ctx context.Context, userID, id, destination int64, date string, payout Money) (CapitalItem, error)
	AddTransfer(ctx context.Context, userID int64, transfer Transfer, key string) (Transfer, bool, error)
	ListTransfers(ctx context.Context, userID int64, filter TransferFilter) ([]Transfer, error)
	GetTransfer(ctx context.Context, userID, id int64) (Transfer, error)
	ReverseTransfer(ctx context.Context, userID, id int64, date string) (Transfer, bool, error)
}
