package transaction

import (
	"context"
	"time"
)

type CategoryTotals struct {
	Category string `json:"category"`
	Income   Money  `json:"income"`
	Expenses Money  `json:"expenses"`
}

type MonthlyReport struct {
	Month      string           `json:"month"`
	Income     Money            `json:"income"`
	Expenses   Money            `json:"expenses"`
	Net        Money            `json:"net"`
	Categories []CategoryTotals `json:"categories"`
}

func (s *Service) GetMonthlyReport(ctx context.Context, userID int64, month string) (MonthlyReport, error) {
	const monthLayout = "2006-01"
	first, err := time.Parse(monthLayout, month)
	if err != nil || first.Year() == 0 || first.Format(monthLayout) != month {
		return MonthlyReport{}, ErrInvalidMonth
	}
	last := time.Date(first.Year(), first.Month()+1, 0, 0, 0, 0, 0, time.UTC)
	report, err := s.repo.GetMonthlyTotals(ctx, userID, first.Format(time.DateOnly), last.Format(time.DateOnly))
	if err != nil {
		return MonthlyReport{}, err
	}
	report.Month = month
	return report, nil
}
