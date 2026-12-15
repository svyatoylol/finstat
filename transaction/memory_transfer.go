package transaction

import "context"

type memoryTransfer struct {
	transfer Transfer
	key      string
}

func (r *memoryRepository) AddTransfer(_ context.Context, userID int64, transfer Transfer, key string) (Transfer, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if key != "" {
		for _, saved := range r.transfers[userID] {
			if saved.key != key {
				continue
			}
			if !saved.transfer.sameMovement(transfer) {
				return Transfer{}, false, ErrTransferConflict
			}
			return saved.transfer, false, nil
		}
	}
	if !r.accountExists(userID, &transfer.FromAccountID) || !r.accountExists(userID, &transfer.ToAccountID) {
		return Transfer{}, false, ErrCapitalNotFound
	}
	transfer.ID = r.nextTransferID
	r.nextTransferID++
	r.transfers[userID] = append(r.transfers[userID], memoryTransfer{transfer: transfer, key: key})
	return transfer, true, nil
}

func (r *memoryRepository) ListTransfers(_ context.Context, userID int64, filter TransferFilter) ([]Transfer, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	transfers := make([]Transfer, 0)
	for _, entry := range r.transfers[userID] {
		transfer := entry.transfer
		if transfer.ID <= filter.AfterID ||
			(filter.AccountID != nil && transfer.FromAccountID != *filter.AccountID && transfer.ToAccountID != *filter.AccountID) ||
			(filter.From != "" && transfer.Date < filter.From) ||
			(filter.To != "" && transfer.Date > filter.To) {
			continue
		}
		transfers = append(transfers, transfer)
		if len(transfers) == filter.Limit {
			break
		}
	}
	return transfers, nil
}

func (r *memoryRepository) GetTransfer(_ context.Context, userID, id int64) (Transfer, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, entry := range r.transfers[userID] {
		if entry.transfer.ID == id {
			return entry.transfer, nil
		}
	}
	return Transfer{}, ErrTransferNotFound
}
