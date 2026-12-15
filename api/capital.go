package api

import (
	"errors"
	"fin-stat/transaction"
	"net/http"
	"strconv"
)

func (s *Server) capitalSummary(w http.ResponseWriter, r *http.Request) {
	userID, ok := capitalUser(w, r)
	if !ok {
		return
	}
	summary, err := s.service.CapitalSummary(r.Context(), userID)
	s.writeCapitalResult(w, http.StatusOK, summary, err)
}

func (s *Server) listCapital(w http.ResponseWriter, r *http.Request) {
	userID, ok := capitalUser(w, r)
	if !ok {
		return
	}
	limit, err := queryInt(r, "limit", transaction.DefaultPageSize)
	if err != nil {
		writeError(w, http.StatusBadRequest, transaction.ErrCapitalInput)
		return
	}
	afterID, err := queryInt64(r, "after_id", -1)
	if err != nil {
		writeError(w, http.StatusBadRequest, transaction.ErrCapitalInput)
		return
	}
	query := r.URL.Query()
	items, err := s.service.ListCapital(r.Context(), userID, transaction.CapitalFilter{
		Kind: transaction.CapitalKind(query.Get("kind")), Status: query.Get("status"),
		Query: query.Get("q"), Limit: limit, AfterID: afterID,
	})
	s.writeCapitalResult(w, http.StatusOK, items, err)
}

func (s *Server) capitalDetails(w http.ResponseWriter, r *http.Request) {
	userID, ok := capitalUser(w, r)
	if !ok {
		return
	}
	id, ok := capitalID(w, r)
	if !ok {
		return
	}
	item, err := s.service.CapitalDetails(r.Context(), userID, id)
	s.writeCapitalResult(w, http.StatusOK, item, err)
}

func (s *Server) createCapitalItem(w http.ResponseWriter, r *http.Request) {
	userID, ok := capitalUser(w, r)
	if !ok {
		return
	}
	var input struct {
		Kind            transaction.CapitalKind `json:"kind"`
		Name            string                  `json:"name"`
		Amount          *transaction.Money      `json:"amount"`
		AnnualRate      *transaction.Money      `json:"annual_rate"`
		StartedOn       string                  `json:"started_on"`
		MaturesOn       string                  `json:"matures_on"`
		SourceAccountID *int64                  `json:"source_account_id"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if input.Amount == nil {
		writeError(w, http.StatusBadRequest, errors.New("amount is required"))
		return
	}
	item, err := s.service.CreateCapitalItem(r.Context(), userID, transaction.CapitalItem{
		Kind: input.Kind, Name: input.Name, Amount: *input.Amount,
		AnnualRate: input.AnnualRate, StartedOn: input.StartedOn, MaturesOn: input.MaturesOn,
		SourceAccountID: input.SourceAccountID,
	})
	s.writeCapitalResult(w, http.StatusCreated, item, err)
}

func (s *Server) setInvestmentValue(w http.ResponseWriter, r *http.Request) {
	userID, ok := capitalUser(w, r)
	if !ok {
		return
	}
	id, ok := capitalID(w, r)
	if !ok {
		return
	}
	var input struct {
		Amount *transaction.Money `json:"amount"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if input.Amount == nil {
		writeError(w, http.StatusBadRequest, errors.New("amount is required"))
		return
	}
	item, err := s.service.SetInvestmentValue(r.Context(), userID, id, *input.Amount)
	s.writeCapitalResult(w, http.StatusOK, item, err)
}

func (s *Server) closeDeposit(w http.ResponseWriter, r *http.Request) {
	userID, ok := capitalUser(w, r)
	if !ok {
		return
	}
	id, ok := capitalID(w, r)
	if !ok {
		return
	}
	var input struct {
		Destination *int64 `json:"destination_account_id"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if input.Destination == nil || *input.Destination < 0 {
		writeError(w, http.StatusBadRequest, errors.New("destination_account_id must be a non-negative account ID"))
		return
	}
	item, err := s.service.CloseDeposit(r.Context(), userID, id, *input.Destination)
	s.writeCapitalResult(w, http.StatusOK, item, err)
}

func capitalUser(w http.ResponseWriter, r *http.Request) (int64, bool) {
	userID, err := userIDFromRequest(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
	}
	return userID, err == nil
}

func capitalID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 0 {
		writeError(w, http.StatusBadRequest, errors.New("invalid capital item id"))
		return 0, false
	}
	return id, true
}

func (s *Server) writeCapitalResult(w http.ResponseWriter, status int, value any, err error) {
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, status, value)
}
