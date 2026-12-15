package transaction

import "context"

func copyCapitalItem(item CapitalItem) CapitalItem {
	if item.AnnualRate != nil {
		rate := *item.AnnualRate
		item.AnnualRate = &rate
	}
	if item.AccruedInterest != nil {
		interest := *item.AccruedInterest
		item.AccruedInterest = &interest
	}
	if item.SourceAccountID != nil {
		source := *item.SourceAccountID
		item.SourceAccountID = &source
	}
	if item.Payout != nil {
		payout := *item.Payout
		destination := *item.DestinationAccountID
		item.Payout, item.DestinationAccountID = &payout, &destination
	}
	return item
}

func (r *memoryRepository) AddCapitalItem(_ context.Context, userID int64, item CapitalItem) (CapitalItem, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	item.ID = r.nextCapitalID
	r.nextCapitalID++
	r.capital[userID] = append(r.capital[userID], copyCapitalItem(item))
	return item, nil
}

func (r *memoryRepository) CapitalItems(_ context.Context, userID int64) ([]CapitalItem, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	items := []CapitalItem{defaultCapitalAccount()}
	for _, item := range r.capital[userID] {
		items = append(items, copyCapitalItem(item))
	}
	activity := make(map[int64]Money)
	for _, tx := range r.data {
		if tx.UserID != userID {
			continue
		}
		id := accountNumber(tx.AccountID)
		switch tx.Type {
		case Incoming:
			activity[id] = activity[id].add(tx.Amount)
		case Outgoing:
			activity[id] = activity[id].sub(tx.Amount)
		}
	}
	for _, entry := range r.transfers[userID] {
		transfer := entry.transfer
		activity[transfer.FromAccountID] = activity[transfer.FromAccountID].sub(transfer.Amount)
		activity[transfer.ToAccountID] = activity[transfer.ToAccountID].add(transfer.Amount)
	}
	for i := range items {
		items[i].activity = activity[items[i].ID]
	}
	applyDepositTransfers(items)
	return items, nil
}

func (r *memoryRepository) SetInvestmentValue(_ context.Context, userID, id int64, amount Money) (CapitalItem, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i, item := range r.capital[userID] {
		if item.ID == id && item.Kind == Investment {
			item.Amount, item.Balance = amount, amount
			r.capital[userID][i] = item
			return item, nil
		}
	}
	return CapitalItem{}, ErrCapitalNotFound
}

func (r *memoryRepository) CloseCapitalDeposit(_ context.Context, userID, id, destination int64, date string, payout Money) (CapitalItem, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i, item := range r.capital[userID] {
		if item.ID != id || item.Kind != Deposit {
			continue
		}
		if item.ClosedOn != "" {
			if *item.DestinationAccountID != destination {
				return CapitalItem{}, ErrDepositClosed
			}
			return copyCapitalItem(item), nil
		}
		item.Balance = Money{}
		item.ClosedOn, item.DestinationAccountID, item.Payout = date, &destination, &payout
		r.capital[userID][i] = item
		return copyCapitalItem(item), nil
	}
	return CapitalItem{}, ErrCapitalNotFound
}

// Caller holds r.mu.
func (r *memoryRepository) accountExists(userID int64, id *int64) bool {
	if accountNumber(id) == 0 {
		return true
	}
	for _, item := range r.capital[userID] {
		if item.ID == *id && item.Kind.isAccount() {
			return true
		}
	}
	return false
}

func accountNumber(id *int64) int64 {
	if id == nil {
		return 0
	}
	return *id
}

func copyTransactionAccount(t Transaction) Transaction {
	id := accountNumber(t.AccountID)
	t.AccountID = nil
	if id != 0 {
		t.AccountID = &id
	}
	return t
}
