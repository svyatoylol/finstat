package api

import (
	"fin-stat/transaction"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestTransferReversal(t *testing.T) {
	testTransferReversal(t, NewHandler(transaction.NewService(transaction.NewMemoryRepository())))
}

func testTransferReversal(t *testing.T, handler http.Handler) {
	t.Helper()
	call := func(method, path, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		return requireStatus(t, request(t, handler, method, path, body), status)
	}
	var savings transaction.CapitalItem
	decode(t, call("POST", "/capital/items", `{"kind":"savings","name":"Reserve","amount":450}`, 201), &savings)
	call("POST", "/transactions", `{"type":"incoming","amount":1000}`, 201)
	body := fmt.Sprintf(`{"from_account_id":0,"to_account_id":%d,"amount":250.50}`, savings.ID)
	var original transaction.Transfer
	decode(t, requireStatus(t, requestTransfer(handler, "7", "transfer-reversal-test", body), 201), &original)

	checkBalances := func(wantSource, wantDestination string) {
		t.Helper()
		var source, destination transaction.CapitalItem
		decode(t, call("GET", "/capital/items/0", "", 200), &source)
		decode(t, call("GET", fmt.Sprintf("/capital/items/%d", savings.ID), "", 200), &destination)
		if source.Balance.String() != wantSource || destination.Balance.String() != wantDestination {
			t.Fatalf("balances = %s, %s; want %s, %s", source.Balance, destination.Balance, wantSource, wantDestination)
		}
	}
	checkBalances("749.50", "700.50")
	capital := call("GET", "/capital", "", 200).Body.String()
	reportPath := "/reports/monthly?month=" + original.Date[:7]
	report := call("GET", reportPath, "", 200).Body.String()
	path := fmt.Sprintf("/transfers/%d/reverse", original.ID)
	otherUser := httptest.NewRequest(http.MethodPost, path, nil)
	otherUser.Header.Set("X-User-ID", "8")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, otherUser)
	requireStatus(t, response, 404)

	var replies [2]*httptest.ResponseRecorder
	var workers sync.WaitGroup
	start := make(chan struct{})
	for i := range replies {
		workers.Go(func() {
			<-start
			replies[i] = request(t, handler, http.MethodPost, path, "")
		})
	}
	close(start)
	workers.Wait()
	firstStatus, secondStatus := replies[0].Code, replies[1].Code
	if !(firstStatus == http.StatusCreated && secondStatus == http.StatusOK ||
		firstStatus == http.StatusOK && secondStatus == http.StatusCreated) {
		t.Fatalf("reversal statuses = %d (%s), %d (%s), want 200 and 201",
			firstStatus, replies[0].Body, secondStatus, replies[1].Body)
	}
	var first, second transaction.Transfer
	decode(t, replies[0], &first)
	decode(t, replies[1], &second)
	if first.ID == 0 || first.ID != second.ID || first.ReversalOfID != original.ID ||
		first.FromAccountID != savings.ID || first.ToAccountID != 0 || first.Amount.String() != "250.50" {
		t.Fatalf("unexpected reversals: %+v, %+v", first, second)
	}
	call("POST", fmt.Sprintf("/transfers/%d/reverse", first.ID), "", 409)

	var history []transaction.Transfer
	decode(t, call("GET", "/transfers?account_id=0", "", 200), &history)
	if len(history) != 2 || history[0].ID != original.ID ||
		history[0].ReversedByID != first.ID || history[1].ReversalOfID != original.ID {
		t.Fatalf("unexpected transfer history: %+v", history)
	}
	var replay transaction.Transfer
	decode(t, requireStatus(t, requestTransfer(handler, "7", "transfer-reversal-test", body), 200), &replay)
	if replay.ID != original.ID || replay.ReversedByID != first.ID {
		t.Fatalf("unexpected replay of original transfer: %+v", replay)
	}
	checkBalances("1000.00", "450.00")
	var summary transaction.CapitalSummary
	decode(t, call("GET", "/capital", "", 200), &summary)
	if summary.Total.String() != "1450.00" {
		t.Fatalf("unexpected total capital: %s (before reversal: %s)", summary.Total, capital)
	}
	if after := call("GET", reportPath, "", 200).Body.String(); after != report {
		t.Fatalf("monthly report changed\nbefore: %s\nafter: %s", report, after)
	}
}
