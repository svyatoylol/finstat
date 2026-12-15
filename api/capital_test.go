package api

import (
	"bytes"
	"fin-stat/transaction"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCapitalPortfolio(t *testing.T) {
	handler := NewHandler(transaction.NewService(transaction.NewMemoryRepository()))
	call := func(method, path, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		response := request(t, handler, method, path, body)
		if response.Code != status {
			t.Fatalf("%s %s: got %d: %s, want %d", method, path, response.Code, response.Body, status)
		}
		return response
	}
	create := func(body string) transaction.CapitalItem {
		t.Helper()
		var item transaction.CapitalItem
		decode(t, call("POST", "/capital/items", body, 201), &item)
		return item
	}
	bank := create(`{"kind":"bank","name":"Everyday","amount":5000}`)
	create(`{"kind":"cash","name":"Wallet","amount":100}`)
	savings := create(`{"kind":"savings","name":"Reserve","amount":1000}`)
	investment := create(`{"kind":"investment","name":"Fund","amount":500}`)
	call("PUT", fmt.Sprintf("/capital/investments/%d/value", investment.ID), `{"amount":800}`, 200)
	deposit := create(fmt.Sprintf(`{"kind":"deposit","name":"Term deposit","amount":1000,"annual_rate":36.5,
		"started_on":"2020-02-28","matures_on":"2020-03-01","source_account_id":%d}`, bank.ID))
	call("POST", "/transactions", `{"type":"incoming","amount":100}`, 201)
	call("POST", "/transactions", fmt.Sprintf(`{"type":"outgoing","amount":30,"account_id":%d}`, bank.ID), 201)
	call("PUT", "/transactions/2", `{"type":"outgoing","amount":30}`, 200)
	call("POST", "/transactions", fmt.Sprintf(`{"type":"outgoing","amount":30,"account_id":%d}`, deposit.ID), 404)

	var filtered []transactionResponse
	decode(t, call("GET", fmt.Sprintf("/transactions?account_id=%d", bank.ID), "", 200), &filtered)
	if len(filtered) != 1 || filtered[0].ID != 2 {
		t.Fatalf("unexpected transactions: %+v", filtered)
	}
	var list []transaction.CapitalItem
	decode(t, call("GET", "/capital/items?kind=accounts_and_cash&q=WAL&limit=1", "", 200), &list)
	if len(list) != 1 || list[0].Kind != transaction.Cash {
		t.Fatalf("unexpected filtered capital list: %+v", list)
	}

	var before transaction.CapitalSummary
	decode(t, call("GET", "/capital", "", 200), &before)
	if before.Total.String() != "6972.00" || before.Deposits.Total.String() != "1002.00" ||
		before.Investments.Total.String() != "800.00" || before.AccountsCash.Total.String() != "4170.00" ||
		before.Savings.Total.String() != "1000.00" || before.Investments.Count != 1 {
		t.Fatalf("unexpected capital summary: %+v", before)
	}

	closePath := fmt.Sprintf("/capital/deposits/%d/close", deposit.ID)
	call("POST", closePath, `{}`, 400)
	call("POST", closePath, fmt.Sprintf(`{"destination_account_id":%d}`, investment.ID), 404)
	destination := fmt.Sprintf(`{"destination_account_id":%d}`, savings.ID)
	for range 2 {
		var closed transaction.CapitalItem
		decode(t, call("POST", closePath, destination, 200), &closed)
		if closed.Payout == nil || closed.Payout.String() != "1002.00" || closed.Balance.String() != "0.00" ||
			closed.AccruedInterest == nil || closed.AccruedInterest.String() != "2.00" {
			t.Fatalf("unexpected closure: %+v", closed)
		}
	}
	call("POST", closePath, `{"destination_account_id":0}`, 409)

	var after transaction.CapitalSummary
	decode(t, call("GET", "/capital", "", 200), &after)
	if after.Total.String() != "6972.00" || after.Deposits.Count != 0 || after.Savings.Total.String() != "2002.00" {
		t.Fatalf("unexpected summary after closure: %+v", after)
	}
	var balance balanceResponse
	decode(t, call("GET", "/balance", "", 200), &balance)
	if balance.Balance.String() != "70.00" {
		t.Fatalf("deposit funding or payout changed ordinary balance: %s", balance.Balance)
	}
	decode(t, call("GET", "/capital/items?kind=deposit&status=closed", "", 200), &list)
	if len(list) != 1 || list[0].ID != deposit.ID {
		t.Fatalf("unexpected closed deposits: %+v", list)
	}

	otherUser := httptest.NewRequest(http.MethodPost, closePath, bytes.NewBufferString(destination))
	otherUser.Header.Set("X-User-ID", "8")
	otherUser.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, otherUser)
	if response.Code != http.StatusNotFound {
		t.Fatalf("closure by another user: status = %d, want 404", response.Code)
	}
}
