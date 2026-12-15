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
	return getMemoryTransfer(r.transfers[userID], id)
}

func getMemoryTransfer(entries []memoryTransfer, id int64) (Transfer, error) {
	for _, entry := range entries {
		if entry.transfer.ID == id {
			return entry.transfer, nil
		}
	}
	return Transfer{}, ErrTransferNotFound
}

func (r *memoryRepository) ReverseTransfer(_ context.Context, userID, id int64, date string) (Transfer, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	entries := r.transfers[userID]
	for i := range entries {
		original := &entries[i].transfer
		if original.ID != id {
			continue
		}
		if original.ReversalOfID != 0 {
			return Transfer{}, false, ErrReverseReversal
		}
		if original.ReversedByID != 0 {
			saved, err := getMemoryTransfer(entries, original.ReversedByID)
			return saved, false, err
		}

		reversal := Transfer{
			ID: r.nextTransferID, FromAccountID: original.ToAccountID, ToAccountID: original.FromAccountID,
			Amount: original.Amount, Date: date, ReversalOfID: id,
		}
		r.nextTransferID++
		original.ReversedByID = reversal.ID
		r.transfers[userID] = append(entries, memoryTransfer{transfer: reversal})
		return reversal, true, nil
	}
	return Transfer{}, false, ErrTransferNotFound
}
