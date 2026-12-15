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
)

type Transfer struct {
	ID            int64  `json:"id"`
	FromAccountID int64  `json:"from_account_id"`
	ToAccountID   int64  `json:"to_account_id"`
	Amount        Money  `json:"amount"`
	Date          string `json:"date"`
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
	return s.repo.AddTransfer(ctx, userID, transfer, key)
}

func (t Transfer) sameMovement(other Transfer) bool {
	return t.FromAccountID == other.FromAccountID && t.ToAccountID == other.ToAccountID &&
		t.Amount.cents.Cmp(&other.Amount.cents) == 0
}
