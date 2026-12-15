package api

import (
	"bytes"
	"fin-stat/transaction"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestAccountTransfers(t *testing.T) {
	testAccountTransfers(t, NewHandler(transaction.NewService(transaction.NewMemoryRepository())))
}

func testAccountTransfers(t *testing.T, handler http.Handler) {
	t.Helper()
	call := func(method, path, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		return requireStatus(t, request(t, handler, method, path, body), status)
	}
	var savings transaction.CapitalItem
	decode(t, call("POST", "/capital/items", `{"kind":"savings","name":"Reserve","amount":450}`, 201), &savings)
	today := time.Now().Format(time.DateOnly)
	call("POST", "/transactions", fmt.Sprintf(`{"type":"incoming","amount":1000,"date":"%s"}`, today), 201)
	call("POST", "/transactions", fmt.Sprintf(`{"type":"outgoing","amount":25,"date":"%s"}`, today), 201)
	reportPath := "/reports/monthly?month=" + today[:7]
	before := call("GET", reportPath, "", 200).Body.String()

	body := fmt.Sprintf(`{"from_account_id":0,"to_account_id":%d,"amount":250.50}`, savings.ID)
	var replies [2]*httptest.ResponseRecorder
	var workers sync.WaitGroup
	start := make(chan struct{})
	for i := range replies {
		workers.Go(func() {
			<-start
			replies[i] = requestTransfer(handler, "7", "transfer-retry", body)
		})
	}
	close(start)
	workers.Wait()
	firstStatus, secondStatus := replies[0].Code, replies[1].Code
	if !(firstStatus == http.StatusCreated && secondStatus == http.StatusOK ||
		firstStatus == http.StatusOK && secondStatus == http.StatusCreated) {
		t.Fatalf("concurrent transfer statuses = %d (%s), %d (%s), want 200 and 201",
			replies[0].Code, replies[0].Body, replies[1].Code, replies[1].Body)
	}
	var first, second transaction.Transfer
	decode(t, replies[0], &first)
	decode(t, replies[1], &second)
	if first.ID == 0 || first.ID != second.ID || first.Amount.String() != "250.50" || first.Date != second.Date {
		t.Fatalf("unexpected transfers: %+v, %+v", first, second)
	}

	requireStatus(t, requestTransfer(handler, "7", "transfer-retry", strings.Replace(body, "250.50", "200", 1)), 409)
	requireStatus(t, requestTransfer(handler, "8", "transfer-retry", body), 404)
	requireStatus(t, requestTransfer(handler, "7", "", `{"from_account_id":0,"to_account_id":0,"amount":1}`), 400)
	requireStatus(t, requestTransfer(handler, "7", "", `{"from_account_id":0,"amount":1}`), 400)

	var source, target transaction.CapitalItem
	decode(t, call("GET", "/capital/items/0", "", 200), &source)
	decode(t, call("GET", fmt.Sprintf("/capital/items/%d", savings.ID), "", 200), &target)
	if source.Balance.String() != "724.50" || target.Balance.String() != "700.50" {
		t.Fatalf("source balance = %s, target balance = %s", source.Balance, target.Balance)
	}
	var report transaction.CapitalSummary
	decode(t, call("GET", "/capital", "", 200), &report)
	if report.Total.String() != "1425.00" {
		t.Fatalf("total capital = %s, want 1425.00", report.Total)
	}
	if after := call("GET", reportPath, "", 200).Body.String(); after != before {
		t.Fatalf("report changed after transfer\nbefore: %s\nafter: %s", before, after)
	}

	reverse := fmt.Sprintf(`{"from_account_id":%d,"to_account_id":0,"amount":10}`, savings.ID)
	requireStatus(t, requestTransfer(handler, "7", "", reverse), 201)
	requireStatus(t, requestTransfer(handler, "7", "", reverse), 201)
	decode(t, call("GET", "/capital/items/0", "", 200), &source)
	if source.Balance.String() != "744.50" {
		t.Fatalf("balance after two unkeyed transfers = %s, want 744.50", source.Balance)
	}
}

func requestTransfer(handler http.Handler, userID, key, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/transfers", bytes.NewBufferString(body))
	req.Header.Set("X-User-ID", userID)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", key)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	return response
}

func requireStatus(t *testing.T, response *httptest.ResponseRecorder, status int) *httptest.ResponseRecorder {
	t.Helper()
	if response.Code != status {
		t.Fatalf("status = %d, want %d: %s", response.Code, status, response.Body)
	}
	return response
}
