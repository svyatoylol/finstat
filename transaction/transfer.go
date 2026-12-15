package transaction

import (
	"context"
	"errors"
	"strings"
)

var (
	ErrTransferAccounts = errors.New("source and destination must be different non-negative account IDs")
	ErrTransferKey      = errors.New("Idempotency-Key must be at most 128 bytes")
	ErrTransferConflict = errors.New("Idempotency-Key has already been used for a different transfer")
	ErrTransferNotFound = errors.New("transfer not found")
	ErrTransferFilter   = errors.New("invalid transfer history filter")
	ErrReverseReversal  = errors.New("a reversal cannot be reversed")
)

type Transfer struct {
	ID            int64  `json:"id"`
	FromAccountID int64  `json:"from_account_id"`
	ToAccountID   int64  `json:"to_account_id"`
	Amount        Money  `json:"amount"`
	Date          string `json:"date"`
	ReversalOfID  int64  `json:"reversal_of_id,omitempty"`
	ReversedByID  int64  `json:"reversed_by_id,omitempty"`
}

const maxTransferPageSize = 200

type TransferFilter struct {
	AccountID *int64
	From      string
	To        string
	AfterID   int64
	Limit     int
}

func (s *Service) CreateTransfer(ctx context.Context, userID int64, transfer Transfer, key string) (Transfer, bool, error) {
	if transfer.FromAccountID < 0 || transfer.ToAccountID < 0 || transfer.FromAccountID == transfer.ToAccountID {
		return Transfer{}, false, ErrTransferAccounts
	}
	if !transfer.Amount.validTransactionAmount() {
		return Transfer{}, false, ErrInvalidAmount
	}
	key = strings.TrimSpace(key)
	if len(key) > 128 || strings.ContainsRune(key, 0) {
		return Transfer{}, false, ErrTransferKey
	}
	transfer.Date = s.today()
	transfer.ReversalOfID = 0
	transfer.ReversedByID = 0
	return s.repo.AddTransfer(ctx, userID, transfer, key)
}

func (t Transfer) sameMovement(other Transfer) bool {
	return t.FromAccountID == other.FromAccountID && t.ToAccountID == other.ToAccountID &&
		t.Amount.cents.Cmp(&other.Amount.cents) == 0
}

func (s *Service) ListTransfers(ctx context.Context, userID int64, filter TransferFilter) ([]Transfer, error) {
	if filter.AfterID < 0 || filter.Limit < 1 || filter.Limit > maxTransferPageSize ||
		(filter.AccountID != nil && *filter.AccountID < 0) {
		return nil, ErrTransferFilter
	}
	if err := validatePeriod(filter.From, filter.To); err != nil {
		return nil, err
	}
	return s.repo.ListTransfers(ctx, userID, filter)
}

func (s *Service) GetTransfer(ctx context.Context, userID, id int64) (Transfer, error) {
	return s.repo.GetTransfer(ctx, userID, id)
}

func (s *Service) ReverseTransfer(ctx context.Context, userID, id int64) (Transfer, bool, error) {
	return s.repo.ReverseTransfer(ctx, userID, id, s.today())
}
