package transaction

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

type CapitalKind string

const (
	Bank       CapitalKind = "bank"
	Cash       CapitalKind = "cash"
	Savings    CapitalKind = "savings"
	Investment CapitalKind = "investment"
	Deposit    CapitalKind = "deposit"
)

var (
	ErrCapitalNotFound = errors.New("capital item or account not found")
	ErrCapitalInput    = errors.New("invalid capital item fields")
	ErrDepositMaturity = errors.New("deposit has not reached maturity")
	ErrDepositClosed   = errors.New("deposit was already closed to another account")
	ErrCapitalRange    = errors.New("deposit balance exceeds the supported range")
)

// CapitalItem.Amount is the opening amount or the last reported investment value.
type CapitalItem struct {
	ID                   int64       `json:"id"`
	Kind                 CapitalKind `json:"kind"`
	Name                 string      `json:"name"`
	Amount               Money       `json:"amount"`
	Balance              Money       `json:"balance"`
	AccruedInterest      *Money      `json:"accrued_interest,omitempty"`
	AnnualRate           *Money      `json:"annual_rate,omitempty"`
	StartedOn            string      `json:"started_on,omitempty"`
	MaturesOn            string      `json:"matures_on,omitempty"`
	SourceAccountID      *int64      `json:"source_account_id,omitempty"`
	ClosedOn             string      `json:"closed_on,omitempty"`
	DestinationAccountID *int64      `json:"destination_account_id,omitempty"`
	Payout               *Money      `json:"payout,omitempty"`
	activity             Money
}

type CapitalFilter struct {
	Kind    CapitalKind
	Status  string
	Query   string
	AfterID int64
	Limit   int
}

type CapitalGroup struct {
	Count int   `json:"count"`
	Total Money `json:"total"`
}

type CapitalSummary struct {
	AsOf         string       `json:"as_of"`
	Deposits     CapitalGroup `json:"deposits"`
	Investments  CapitalGroup `json:"investments"`
	AccountsCash CapitalGroup `json:"accounts_and_cash"`
	Savings      CapitalGroup `json:"savings"`
	Total        Money        `json:"total_capital"`
}

func (k CapitalKind) isAccount() bool {
	return k == Bank || k == Cash || k == Savings
}

func (k CapitalKind) valid() bool {
	return k.isAccount() || k == Investment || k == Deposit
}

func (s *Service) CreateCapitalItem(ctx context.Context, userID int64, item CapitalItem) (CapitalItem, error) {
	item.Name = strings.TrimSpace(item.Name)
	if !item.Kind.valid() || item.Name == "" || strings.ContainsRune(item.Name, 0) || utf8.RuneCountInString(item.Name) > 120 ||
		!item.Amount.cents.IsInt64() ||
		item.Amount.cents.Int64() < -maxTransactionCents || item.Amount.cents.Int64() > maxTransactionCents {
		return CapitalItem{}, ErrCapitalInput
	}
	today := s.today()
	if item.Kind == Deposit {
		if !item.Amount.validTransactionAmount() || item.AnnualRate == nil ||
			item.AnnualRate.cents.Sign() < 0 || !item.AnnualRate.cents.IsInt64() ||
			item.AnnualRate.cents.Int64() > 99_999 || !validDate(item.StartedOn) ||
			item.StartedOn > today ||
			(item.MaturesOn != "" && (!validDate(item.MaturesOn) || item.MaturesOn <= item.StartedOn)) {
			return CapitalItem{}, ErrCapitalInput
		}
		if item.SourceAccountID != nil && *item.SourceAccountID != 0 {
			accounts, err := s.repo.CapitalItems(ctx, userID)
			if err != nil {
				return CapitalItem{}, err
			}
			found := false
			for _, account := range accounts {
				if account.ID == *item.SourceAccountID && account.Kind.isAccount() {
					found = true
					break
				}
			}
			if !found {
				return CapitalItem{}, ErrCapitalNotFound
			}
		}
	} else if item.AnnualRate != nil || item.StartedOn != "" || item.MaturesOn != "" ||
		item.SourceAccountID != nil ||
		(item.Kind == Investment && item.Amount.cents.Sign() < 0) {
		return CapitalItem{}, ErrCapitalInput
	}

	item.ClosedOn, item.DestinationAccountID, item.Payout, item.activity = "", nil, nil, Money{}
	item.AccruedInterest = nil
	if err := valueCapitalItem(&item, today); err != nil {
		return CapitalItem{}, err
	}
	return s.repo.AddCapitalItem(ctx, userID, item)
}

func (s *Service) SetInvestmentValue(ctx context.Context, userID, id int64, amount Money) (CapitalItem, error) {
	if amount.cents.Sign() < 0 || !amount.cents.IsInt64() || amount.cents.Int64() > maxTransactionCents {
		return CapitalItem{}, ErrCapitalInput
	}
	return s.repo.SetInvestmentValue(ctx, userID, id, amount)
}

func (s *Service) CapitalDetails(ctx context.Context, userID, id int64) (CapitalItem, error) {
	items, err := s.repo.CapitalItems(ctx, userID)
	if err != nil {
		return CapitalItem{}, err
	}
	for _, item := range items {
		if item.ID == id {
			err := valueCapitalItem(&item, s.today())
			return item, err
		}
	}
	return CapitalItem{}, ErrCapitalNotFound
}

func (s *Service) ListCapital(ctx context.Context, userID int64, filter CapitalFilter) ([]CapitalItem, error) {
	const accountsAndCash CapitalKind = "accounts_and_cash"
	if (filter.Kind != "" && !filter.Kind.valid() && filter.Kind != accountsAndCash) ||
		(filter.Status != "" && filter.Status != "active" && filter.Status != "closed") ||
		filter.Limit < 1 || filter.Limit > 200 || filter.AfterID < -1 {
		return nil, ErrCapitalInput
	}
	items, err := s.repo.CapitalItems(ctx, userID)
	if err != nil {
		return nil, err
	}
	asOf := s.today()
	query := strings.ToLower(filter.Query)
	result := make([]CapitalItem, 0)
	for _, item := range items {
		matchesKind := filter.Kind == "" || item.Kind == filter.Kind ||
			(filter.Kind == accountsAndCash && (item.Kind == Bank || item.Kind == Cash))
		if item.ID <= filter.AfterID || !matchesKind ||
			(filter.Status == "active" && item.ClosedOn != "") || (filter.Status == "closed" && item.ClosedOn == "") ||
			!strings.Contains(strings.ToLower(item.Name), query) {
			continue
		}
		if err := valueCapitalItem(&item, asOf); err != nil {
			return nil, err
		}
		result = append(result, item)
		if len(result) == filter.Limit {
			break
		}
	}
	return result, nil
}

func (s *Service) CapitalSummary(ctx context.Context, userID int64) (CapitalSummary, error) {
	items, err := s.repo.CapitalItems(ctx, userID)
	if err != nil {
		return CapitalSummary{}, err
	}
	summary := CapitalSummary{AsOf: s.today()}
	for _, item := range items {
		if item.ClosedOn != "" {
			continue
		}
		if err := valueCapitalItem(&item, summary.AsOf); err != nil {
			return CapitalSummary{}, err
		}
		var group *CapitalGroup
		switch item.Kind {
		case Bank, Cash:
			group = &summary.AccountsCash
		case Savings:
			group = &summary.Savings
		case Investment:
			group = &summary.Investments
		case Deposit:
			group = &summary.Deposits
		}
		group.Count++
		group.Total = group.Total.add(item.Balance)
		summary.Total = summary.Total.add(item.Balance)
	}
	return summary, nil
}

func (s *Service) CloseDeposit(ctx context.Context, userID, id, destination int64) (CapitalItem, error) {
	items, err := s.repo.CapitalItems(ctx, userID)
	if err != nil {
		return CapitalItem{}, err
	}
	var deposit CapitalItem
	destinationExists := false
	for _, item := range items {
		if item.ID == id && item.Kind == Deposit {
			deposit = item
		}
		if item.ID == destination && item.Kind.isAccount() {
			destinationExists = true
		}
	}
	if deposit.ID == 0 || !destinationExists {
		return CapitalItem{}, ErrCapitalNotFound
	}
	if deposit.ClosedOn != "" {
		if *deposit.DestinationAccountID != destination {
			return CapitalItem{}, ErrDepositClosed
		}
		err := valueCapitalItem(&deposit, s.today())
		return deposit, err
	}
	today := s.today()
	if deposit.MaturesOn != "" && today < deposit.MaturesOn {
		return CapitalItem{}, ErrDepositMaturity
	}
	if err := valueCapitalItem(&deposit, today); err != nil {
		return CapitalItem{}, err
	}
	closed, err := s.repo.CloseCapitalDeposit(ctx, userID, id, destination, today, deposit.Balance)
	if err != nil {
		return CapitalItem{}, err
	}
	err = valueCapitalItem(&closed, today)
	return closed, err
}

func valueCapitalItem(item *CapitalItem, asOf string) error {
	if item.ClosedOn != "" {
		item.Balance = Money{}
		interest := item.Payout.sub(item.Amount)
		item.AccruedInterest = &interest
		return nil
	}
	if item.Kind != Deposit {
		item.Balance = item.Amount.add(item.activity)
		return nil
	}
	if asOf <= item.StartedOn {
		item.Balance = item.Amount
		item.AccruedInterest = new(Money)
		return nil
	}
	if item.MaturesOn != "" && item.MaturesOn < asOf {
		asOf = item.MaturesOn
	}
	start, _ := time.Parse(time.DateOnly, item.StartedOn)
	end, _ := time.Parse(time.DateOnly, asOf)
	days := (end.Unix() - start.Unix()) / 86400

	value, err := compoundDeposit(item.Amount, item.AnnualRate.cents.Int64(), days)
	if err != nil {
		return err
	}
	item.Balance = value
	interest := value.sub(item.Amount)
	item.AccruedInterest = &interest
	return nil
}

func defaultCapitalAccount() CapitalItem {
	return CapitalItem{Kind: Bank, Name: "Основной"}
}

func applyDepositTransfers(items []CapitalItem) {
	transfers := make(map[int64]Money)
	for _, item := range items {
		if item.SourceAccountID != nil {
			id := *item.SourceAccountID
			transfers[id] = transfers[id].sub(item.Amount)
		}
		if item.Payout != nil {
			id := *item.DestinationAccountID
			transfers[id] = transfers[id].add(*item.Payout)
		}
	}
	for i := range items {
		items[i].activity = items[i].activity.add(transfers[items[i].ID])
	}
}
