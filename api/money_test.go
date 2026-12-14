package api

import (
	"encoding/json"
	"fin-stat/transaction"
	"net/http"
	"testing"
)

func TestTransactionAmountsAreExact(t *testing.T) {
	handler := NewHandler(transaction.NewService(transaction.NewMemoryRepository()))
	for _, amount := range []string{"0.10", "2e-1", "999999999999.99"} {
		response := request(t, handler, http.MethodPost, "/transactions", `{"type":"incoming","amount":`+amount+`}`)
		if response.Code != http.StatusCreated {
			t.Fatalf("create with amount %s: got %d: %s", amount, response.Code, response.Body)
		}
	}

	for _, amount := range []string{"0.001", "1.005", "1000000000000", "999999999999.99001", "1e2147483647", "-1", "0", `"1.50"`} {
		body := `{"type":"incoming","amount":` + amount + `}`
		for _, method := range []struct{ verb, path string }{
			{http.MethodPost, "/transactions"},
			{http.MethodPut, "/transactions/1"},
		} {
			response := request(t, handler, method.verb, method.path, body)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("%s with amount %s: status = %d, want 400", method.verb, amount, response.Code)
			}
		}
	}

	response := request(t, handler, http.MethodGet, "/balance", "")
	var body struct{ Balance json.RawMessage }
	decode(t, response, &body)
	if response.Code != http.StatusOK || string(body.Balance) != "1000000000000.29" {
		t.Fatalf("balance = %s (status %d), want 1000000000000.29", body.Balance, response.Code)
	}
}
