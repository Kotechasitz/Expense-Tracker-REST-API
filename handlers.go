package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type server struct {
	db *sql.DB
}

func routes(db *sql.DB) http.Handler {
	s := &server{db: db}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /transactions", s.handleCreate)
	mux.HandleFunc("GET /transactions", s.handleList)
	mux.HandleFunc("GET /transactions/{id}", s.handleGet)
	mux.HandleFunc("PUT /transactions/{id}", s.handleUpdate)
	mux.HandleFunc("DELETE /transactions/{id}", s.handleDelete)
	mux.HandleFunc("GET /summary", s.handleSummary)
	return mux
}

func (s *server) handleCreate(w http.ResponseWriter, r *http.Request) {
	t, ok := readTransaction(w, r)
	if !ok {
		return
	}
	created, err := createTransaction(s.db, t)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *server) handleList(w http.ResponseWriter, r *http.Request) {
	month := r.URL.Query().Get("month")
	if month != "" && !validMonth(month) {
		writeError(w, http.StatusBadRequest, "month must be YYYY-MM")
		return
	}
	txType := r.URL.Query().Get("type")
	if txType != "" && !validType(txType) {
		writeError(w, http.StatusBadRequest, "type must be income or expense")
		return
	}
	list, err := listTransactions(s.db, month, txType)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *server) handleGet(w http.ResponseWriter, r *http.Request) {
	id, ok := readID(w, r)
	if !ok {
		return
	}
	t, err := getTransaction(s.db, id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "transaction not found")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *server) handleUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := readID(w, r)
	if !ok {
		return
	}
	t, ok := readTransaction(w, r)
	if !ok {
		return
	}
	updated, err := updateTransaction(s.db, id, t)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "transaction not found")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *server) handleDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := readID(w, r)
	if !ok {
		return
	}
	err := deleteTransaction(s.db, id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "transaction not found")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) handleSummary(w http.ResponseWriter, r *http.Request) {
	month := r.URL.Query().Get("month")
	if !validMonth(month) {
		writeError(w, http.StatusBadRequest, "month is required and must be YYYY-MM")
		return
	}
	sum, err := monthlySummary(s.db, month)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

// readTransaction decodes and validates the request body. On failure it has
// already written a 400 response and returns ok == false.
func readTransaction(w http.ResponseWriter, r *http.Request) (Transaction, bool) {
	var t Transaction
	if err := json.NewDecoder(r.Body).Decode(&t); err != nil {
		if msg, ok := isAmountError(err); ok {
			writeError(w, http.StatusBadRequest, msg)
		} else {
			writeError(w, http.StatusBadRequest, "invalid JSON body")
		}
		return Transaction{}, false
	}
	t.Category = strings.TrimSpace(t.Category)

	var msg string
	switch {
	case !validType(t.Type):
		msg = "type must be income or expense"
	case t.Amount <= 0: // field missing from the body
		msg = "amount is required and must be greater than 0"
	case t.Category == "":
		msg = "category is required"
	case !validDate(t.Date):
		msg = "date must be YYYY-MM-DD"
	}
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return Transaction{}, false
	}
	return t, true
}

func readID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id must be a number")
		return 0, false
	}
	return id, true
}

func validType(t string) bool { return t == "income" || t == "expense" }

func validDate(d string) bool {
	_, err := time.Parse("2006-01-02", d)
	return err == nil
}

func validMonth(m string) bool {
	_, err := time.Parse("2006-01", m)
	return err == nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// serverError logs the real error and sends the client a generic message.
func serverError(w http.ResponseWriter, err error) {
	log.Printf("internal error: %v", err)
	writeError(w, http.StatusInternalServerError, "internal server error")
}
