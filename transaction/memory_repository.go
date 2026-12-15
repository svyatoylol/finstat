package transaction

import (
	"context"
	"slices"
	"strings"
	"sync"
)

var _ Repository = (*memoryRepository)(nil)

type memoryRepository struct {
	mu             sync.Mutex
	data           []Transaction
	nextID         int64
	capital        map[int64][]CapitalItem
	nextCapitalID  int64
	transfers      map[int64][]memoryTransfer
	nextTransferID int64
}

func NewMemoryRepository() *memoryRepository {
	return &memoryRepository{
		nextID: 1, capital: make(map[int64][]CapitalItem), nextCapitalID: 1,
		transfers: make(map[int64][]memoryTransfer), nextTransferID: 1,
	}
}

func (r *memoryRepository) Add(_ context.Context, t Transaction) (Transaction, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.accountExists(t.UserID, t.AccountID) {
		return Transaction{}, ErrCapitalNotFound
	}
	t.ID = r.nextID
	r.nextID++
	r.data = append(r.data, copyTransactionAccount(t))
	return copyTransactionAccount(t), nil
}

func (r *memoryRepository) GetByID(_ context.Context, userID, id int64) (Transaction, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, t := range r.data {
		if t.ID == id && t.UserID == userID {
			return copyTransactionAccount(t), nil
		}
	}
	return Transaction{}, ErrNotFound
}

func (r *memoryRepository) GetFiltered(_ context.Context, f Filter) ([]Transaction, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	var filtered []Transaction
	limit := f.Limit
	if limit <= 0 {
		limit = DefaultPageSize
	}
	for _, tx := range r.data {
		if tx.UserID != f.UserID {
			continue
		}
		if f.Type != nil && tx.Type != *f.Type {
			continue
		}
		if f.Category != nil && tx.Category != *f.Category {
			continue
		}
		if f.AfterID > 0 && tx.ID <= f.AfterID {
			continue
		}
		if f.AccountID != nil && *f.AccountID != accountNumber(tx.AccountID) {
			continue
		}
		if (f.From != "" || f.To != "") && tx.Date == "" {
			continue
		}
		if (f.From != "" && tx.Date < f.From) || (f.To != "" && tx.Date > f.To) {
			continue
		}
		filtered = append(filtered, copyTransactionAccount(tx))
		if len(filtered) >= limit {
			break
		}
	}
	return filtered, nil
}

func (r *memoryRepository) GetBalance(_ context.Context, userID int64) (Money, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	var balance Money
	for _, tx := range r.data {
		if tx.UserID != userID {
			continue
		}
		if tx.Type == Incoming {
			balance = balance.add(tx.Amount)
		} else if tx.Type == Outgoing {
			balance = balance.sub(tx.Amount)
		}
	}
	return balance, nil
}

func (r *memoryRepository) GetMonthlyTotals(_ context.Context, userID int64, from, to string) (MonthlyReport, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	var income, expenses Money
	byCategory := make(map[string]CategoryTotals)
	for _, tx := range r.data {
		if tx.UserID != userID || tx.Date < from || tx.Date > to {
			continue
		}
		category := byCategory[tx.Category]
		category.Category = tx.Category
		switch tx.Type {
		case Incoming:
			category.Income = category.Income.add(tx.Amount)
			income = income.add(tx.Amount)
		case Outgoing:
			category.Expenses = category.Expenses.add(tx.Amount)
			expenses = expenses.add(tx.Amount)
		}
		byCategory[tx.Category] = category
	}

	categories := make([]CategoryTotals, 0, len(byCategory))
	for _, category := range byCategory {
		categories = append(categories, category)
	}
	slices.SortFunc(categories, func(a, b CategoryTotals) int {
		return strings.Compare(a.Category, b.Category)
	})
	return MonthlyReport{
		Income: income, Expenses: expenses, Net: income.sub(expenses),
		Categories: categories,
	}, nil
}

func (r *memoryRepository) Delete(_ context.Context, userID, id int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for i, t := range r.data {
		if t.ID == id && t.UserID == userID {
			r.data = append(r.data[:i], r.data[i+1:]...)
			return nil
		}
	}
	return ErrNotFound
}

func (r *memoryRepository) Update(_ context.Context, userID int64, t Transaction) (Transaction, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for i, tx := range r.data {
		if tx.ID == t.ID && tx.UserID == userID {
			if !r.accountExists(userID, t.AccountID) {
				return Transaction{}, ErrNotFound
			}
			t.UserID = userID
			if t.AccountID == nil {
				t.AccountID = tx.AccountID
			}
			if t.Date == "" {
				t.Date = tx.Date
			}
			r.data[i] = copyTransactionAccount(t)
			return copyTransactionAccount(t), nil
		}
	}
	return Transaction{}, ErrNotFound
}
