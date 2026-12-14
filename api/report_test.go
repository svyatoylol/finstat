package api

import (
	"context"
	"fin-stat/transaction"
	"net/http"
	"reflect"
	"testing"
)

func TestMonthlyReport(t *testing.T) {
	repo := transaction.NewMemoryRepository()
	handler := NewHandler(transaction.NewService(repo))
	for _, tx := range []transaction.Transaction{
		{UserID: 7, Type: transaction.Incoming, Amount: mustAmount(t, "0.10"), Category: "work", Date: "2024-02-01"},
		{UserID: 7, Type: transaction.Incoming, Amount: mustAmount(t, "0.20"), Category: "work", Date: "2024-02-15"},
		{UserID: 7, Type: transaction.Outgoing, Amount: mustAmount(t, "0.11"), Category: "work", Date: "2024-02-29"},
		{UserID: 7, Type: transaction.Outgoing, Amount: mustAmount(t, "0.02"), Date: "2024-02-29"},
		{UserID: 7, Type: transaction.Outgoing, Amount: mustAmount(t, "50"), Date: "2024-01-31"},
		{UserID: 7, Type: transaction.Outgoing, Amount: mustAmount(t, "50"), Date: "2024-03-01"},
		{UserID: 7, Type: transaction.Outgoing, Amount: mustAmount(t, "50")},
		{UserID: 8, Type: transaction.Outgoing, Amount: mustAmount(t, "50"), Date: "2024-02-29"},
	} {
		if _, err := repo.Add(context.Background(), tx); err != nil {
			t.Fatal(err)
		}
	}

	response := request(t, handler, http.MethodGet, "/reports/monthly?month=2024-02", "")
	if response.Code != http.StatusOK {
		t.Fatalf("report status = %d, want 200", response.Code)
	}
	var report transaction.MonthlyReport
	decode(t, response, &report)
	want := transaction.MonthlyReport{
		Month: "2024-02", Income: mustAmount(t, "0.30"), Expenses: mustAmount(t, "0.13"), Net: mustAmount(t, "0.17"),
		Categories: []transaction.CategoryTotals{
			{Category: "", Expenses: mustAmount(t, "0.02")},
			{Category: "work", Income: mustAmount(t, "0.30"), Expenses: mustAmount(t, "0.11")},
		},
	}
	if !reflect.DeepEqual(report, want) {
		t.Fatalf("report = %+v, want %+v", report, want)
	}

	response = request(t, handler, http.MethodGet, "/reports/monthly?month=2024-04", "")
	var empty transaction.MonthlyReport
	decode(t, response, &empty)
	if !reflect.DeepEqual(empty, transaction.MonthlyReport{Month: "2024-04", Categories: []transaction.CategoryTotals{}}) {
		t.Fatalf("unexpected empty report: %+v", empty)
	}

	for _, filter := range []struct {
		query string
		ids   []int64
	}{
		{"from=2024-02-01&to=2024-02-29&category=work&after_id=1&limit=2", []int64{2, 3}},
		{"from=2024-02-29", []int64{3, 4, 6}},
		{"to=2024-02-01", []int64{1, 5}},
		{"", []int64{1, 2, 3, 4, 5, 6, 7}},
	} {
		t.Run(filter.query, func(t *testing.T) {
			response := request(t, handler, http.MethodGet, "/transactions?"+filter.query, "")
			var items []transactionResponse
			decode(t, response, &items)
			var ids []int64
			for _, item := range items {
				ids = append(ids, item.ID)
				if item.ID == 7 && item.Date != nil {
					t.Fatalf("legacy date = %v, want null", item.Date)
				}
			}
			if !reflect.DeepEqual(ids, filter.ids) {
				t.Fatalf("ids = %v, want %v", ids, filter.ids)
			}
		})
	}
}

func mustAmount(t *testing.T, value string) transaction.Money {
	t.Helper()
	amount, err := transaction.ParseAmount(value)
	if err != nil {
		t.Fatal(err)
	}
	return amount
}

func TestTransactionDateWrites(t *testing.T) {
	handler := NewHandler(transaction.NewService(transaction.NewMemoryRepository()))
	for _, step := range []struct {
		method, path, body, date string
		status                   int
	}{
		{http.MethodPost, "/transactions", `{"type":"incoming","amount":7,"date":"2024-02-29"}`, "2024-02-29", http.StatusCreated},
		{http.MethodPut, "/transactions/1", `{"type":"incoming","amount":8}`, "2024-02-29", http.StatusOK},
		{http.MethodPut, "/transactions/1", `{"type":"incoming","amount":8,"date":"2024-03-01"}`, "2024-03-01", http.StatusOK},
		{http.MethodGet, "/transactions/1", "", "2024-03-01", http.StatusOK},
	} {
		response := request(t, handler, step.method, step.path, step.body)
		if response.Code != step.status {
			t.Fatalf("%s %s: status = %d, want %d", step.method, step.path, response.Code, step.status)
		}
		var item transactionResponse
		decode(t, response, &item)
		if item.Date == nil || *item.Date != step.date {
			t.Fatalf("%s %s: date = %v, want %s", step.method, step.path, item.Date, step.date)
		}
	}

	for _, invalid := range []struct{ method, path, body string }{
		{http.MethodPost, "/transactions", `{"type":"incoming","amount":7,"date":"2023-02-29"}`},
		{http.MethodPut, "/transactions/1", `{"type":"incoming","amount":7,"date":"2024-2-29"}`},
		{http.MethodGet, "/transactions?from=2024-02-29&to=2024-02-01", ""},
		{http.MethodGet, "/transactions?to=2024-02-30", ""},
		{http.MethodGet, "/reports/monthly?month=2024-13", ""},
		{http.MethodGet, "/reports/monthly", ""},
	} {
		response := request(t, handler, invalid.method, invalid.path, invalid.body)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("%s %s: status = %d, want 400", invalid.method, invalid.path, response.Code)
		}
	}
}
