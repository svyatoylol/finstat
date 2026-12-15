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
