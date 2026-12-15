package transaction

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var (
	ErrInvalidType   = errors.New("invalid transaction type")
	ErrInvalidDate   = errors.New("date must be a valid YYYY-MM-DD")
	ErrInvalidPeriod = errors.New("from must be on or before to")
	ErrInvalidMonth  = errors.New("month must be a valid YYYY-MM")
)

type Service struct {
	repo Repository
	now  func() time.Time
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo, now: time.Now}
}

func (s *Service) today() string {
	return s.now().Format(time.DateOnly)
}

func validate(t Transaction) error {
	if !t.Amount.validTransactionAmount() {
		return ErrInvalidAmount
	}
	if t.Type != Incoming && t.Type != Outgoing {
		return ErrInvalidType
	}
	if t.Date != "" && !validDate(t.Date) {
		return ErrInvalidDate
	}
	return nil
}

func (s *Service) GetBalance(ctx context.Context, userID int64) (Money, error) {
	balance, err := s.repo.GetBalance(ctx, userID)
	if err != nil {
		return Money{}, fmt.Errorf("get balance: %w", err)
	}
	return balance, nil
}

func (s *Service) AddTransaction(ctx context.Context, t Transaction) (Transaction, error) {
	if err := validate(t); err != nil {
		return Transaction{}, err
	}
	if t.Date == "" {
		t.Date = s.today()
	}
	return s.repo.Add(ctx, t)
}

func (s *Service) GetAllByType(ctx context.Context, userID int64, tType TransactionType) ([]Transaction, error) {
	return s.GetAllByTypePage(ctx, userID, tType, 0, 0)
}

func (s *Service) GetFiltered(ctx context.Context, f Filter) ([]Transaction, error) {
	if err := validatePeriod(f.From, f.To); err != nil {
		return nil, err
	}
	return s.repo.GetFiltered(ctx, f)
}

func validatePeriod(from, to string) error {
	if (from != "" && !validDate(from)) || (to != "" && !validDate(to)) {
		return ErrInvalidDate
	}
	if from != "" && to != "" && from > to {
		return ErrInvalidPeriod
	}
	return nil
}

func validDate(value string) bool {
	date, err := time.Parse(time.DateOnly, value)
	return err == nil && date.Year() > 0 && date.Format(time.DateOnly) == value
}

func (s *Service) GetAllPage(ctx context.Context, userID int64, limit int, afterID int64) ([]Transaction, error) {
	return s.repo.GetFiltered(ctx, Filter{
		UserID:  userID,
		Limit:   limit,
		AfterID: afterID,
	})
}

func (s *Service) GetAllByTypePage(ctx context.Context, userID int64, tType TransactionType, limit int, afterID int64) ([]Transaction, error) {
	return s.repo.GetFiltered(ctx, Filter{
		UserID:  userID,
		Type:    &tType,
		Limit:   limit,
		AfterID: afterID,
	})
}

func (s *Service) GetAllByCategory(ctx context.Context, userID int64, category string) ([]Transaction, error) {
	return s.GetAllByCategoryPage(ctx, userID, category, 0, 0)
}

func (s *Service) GetAllByCategoryPage(ctx context.Context, userID int64, category string, limit int, afterID int64) ([]Transaction, error) {
	return s.repo.GetFiltered(ctx, Filter{
		UserID:   userID,
		Category: &category,
		Limit:    limit,
		AfterID:  afterID,
	})
}

func (s *Service) DeleteTransaction(ctx context.Context, userID, id int64) error {
	return s.repo.Delete(ctx, userID, id)
}

func (s *Service) UpdateTransaction(ctx context.Context, userID int64, t Transaction) (Transaction, error) {
	if err := validate(t); err != nil {
		return Transaction{}, err
	}
	return s.repo.Update(ctx, userID, t)
}

func (s *Service) GetByID(ctx context.Context, userID, id int64) (Transaction, error) {
	return s.repo.GetByID(ctx, userID, id)
}
