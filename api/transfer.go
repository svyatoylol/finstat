package api

import (
	"errors"
	"fin-stat/transaction"
	"net/http"
)

func (s *Server) createTransfer(w http.ResponseWriter, r *http.Request) {
	userID, ok := capitalUser(w, r)
	if !ok {
		return
	}
	var input struct {
		From   *int64            `json:"from_account_id"`
		To     *int64            `json:"to_account_id"`
		Amount transaction.Money `json:"amount"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if input.From == nil || input.To == nil {
		writeError(w, http.StatusBadRequest, errors.New("from_account_id and to_account_id are required"))
		return
	}
	transfer, created, err := s.service.CreateTransfer(r.Context(), userID, transaction.Transfer{
		FromAccountID: *input.From, ToAccountID: *input.To, Amount: input.Amount,
	}, r.Header.Get("Idempotency-Key"))
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, transfer)
}
