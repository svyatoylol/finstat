package transaction

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestDepositAccruesUntilMaturity(t *testing.T) {
	ctx := context.Background()
	service := NewService(NewMemoryRepository())
	today, _ := time.Parse(time.DateOnly, "2024-02-28")
	service.now = func() time.Time { return today }
	rate := mustAmount(t, "36.50")
	item, err := service.CreateCapitalItem(ctx, 7, CapitalItem{
		Kind: Deposit, Name: "Deposit", Amount: mustAmount(t, "1000"),
		AnnualRate: &rate, StartedOn: "2024-02-28", MaturesOn: "2024-03-09",
	})
	if err != nil || item.Balance.String() != "1000.00" {
		t.Fatalf("opening balance = %s, error = %v", item.Balance, err)
	}
	if _, err := service.CloseDeposit(ctx, 7, item.ID, 0); !errors.Is(err, ErrDepositMaturity) {
		t.Fatalf("early closure error = %v", err)
	}
	for _, step := range []struct {
		date string
		want string
	}{
		{"2024-02-29", "1001.00"},
		{"2024-03-09", "1010.05"},
		{"2024-03-14", "1010.05"},
	} {
		today, _ = time.Parse(time.DateOnly, step.date)
		report, err := service.CapitalSummary(ctx, 7)
		if err != nil || report.Total.String() != step.want {
			t.Fatalf("balance on %s = %s, error = %v, want %s", step.date, report.Total, err, step.want)
		}
	}
	var requests sync.WaitGroup
	for range 2 {
		requests.Go(func() {
			closed, err := service.CloseDeposit(ctx, 7, item.ID, 0)
			if err != nil || closed.Payout == nil || closed.Payout.String() != "1010.05" {
				t.Errorf("closed deposit = %+v, error = %v", closed, err)
			}
		})
	}
	requests.Wait()
	report, err := service.CapitalSummary(ctx, 7)
	if err != nil || report.Deposits.Count != 0 || report.AccountsCash.Total.String() != "1010.05" {
		t.Fatalf("capital after concurrent closures = %+v, error = %v", report, err)
	}
}

func TestDepositRoundsHalfCentUp(t *testing.T) {
	rate := mustAmount(t, "1")
	item := CapitalItem{Kind: Deposit, Amount: mustAmount(t, "182.50"), AnnualRate: &rate, StartedOn: "2024-02-28"}
	if err := valueCapitalItem(&item, "2024-02-29"); err != nil || item.Balance.String() != "182.51" {
		t.Fatalf("balance = %s, error = %v", item.Balance, err)
	}
}
