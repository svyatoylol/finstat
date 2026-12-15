package api

import (
	"errors"
	"fin-stat/transaction"
	"net/http"
	"strconv"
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
	s.writeTransferMutation(w, transfer, created, err)
}

func (s *Server) listTransfers(w http.ResponseWriter, r *http.Request) {
	userID, ok := capitalUser(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	filter := transaction.TransferFilter{From: query.Get("from"), To: query.Get("to")}
	var err error
	if filter.Limit, err = queryInt(r, "limit", transaction.DefaultPageSize); err != nil {
		writeError(w, http.StatusBadRequest, transaction.ErrTransferFilter)
		return
	}
	if filter.AfterID, err = queryInt64(r, "after_id", 0); err != nil {
		writeError(w, http.StatusBadRequest, transaction.ErrTransferFilter)
		return
	}
	if value := query.Get("account_id"); value != "" {
		id, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, transaction.ErrTransferFilter)
			return
		}
		filter.AccountID = &id
	}
	transfers, err := s.service.ListTransfers(r.Context(), userID, filter)
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, transfers)
}

func (s *Server) transferDetails(w http.ResponseWriter, r *http.Request) {
	userID, ok := capitalUser(w, r)
	if !ok {
		return
	}
	id, ok := transferID(w, r)
	if !ok {
		return
	}
	transfer, err := s.service.GetTransfer(r.Context(), userID, id)
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, transfer)
}

func (s *Server) reverseTransfer(w http.ResponseWriter, r *http.Request) {
	userID, ok := capitalUser(w, r)
	if !ok {
		return
	}
	id, ok := transferID(w, r)
	if !ok {
		return
	}
	transfer, created, err := s.service.ReverseTransfer(r.Context(), userID, id)
	s.writeTransferMutation(w, transfer, created, err)
}

func transferID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, errors.New("invalid transfer id"))
		return 0, false
	}
	return id, true
}

func (s *Server) writeTransferMutation(w http.ResponseWriter, transfer transaction.Transfer, created bool, err error) {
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
